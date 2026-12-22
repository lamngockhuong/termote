import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  save: vi.fn(),
  byId: vi.fn(),
  base: vi.fn(),
}))
vi.mock('../hooks/use-pr-triggers', () => ({
  savePRTrigger: (...a: unknown[]) => api.save(...a),
  prTriggerById: (...a: unknown[]) => api.byId(...a),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPRTriggerDefaultBase: (w: string) => api.base(w),
}))

import { OpenMachineContext } from '../contexts/open-machine-context'
import { type PRTrigger, RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { UnansweredSave } from '../utils/settled-save'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  DEFAULT_PR_PROMPT,
  PRTriggerEditSheet,
  parseLogins,
  prTriggerErrorText,
} from './pr-trigger-edit-sheet'

const t = tFor('en')

const GROUPS = [
  { id: 'w1', name: 'acme-api' },
  { id: 'w2', name: 'web' },
]
// w3 is hidden here: named under the common label, not offered
const NAMED = [...GROUPS, { id: 'w3', name: 'Hidden' }]

const TRIGGER: PRTrigger = {
  id: 'r1',
  title: 'Team reviews',
  repoLabel: 'api',
  workspace: 'w3',
  authors: [
    { id: 101, login: 'alice' },
    { id: 102, login: 'bob' },
  ],
  base: 'main',
  drafts: true,
  rereview: true,
  quietMinutes: 30,
  maxRounds: 3,
  prompt: 'Review it',
  run: { kind: 'codex', mode: 'read-only', branch: 'review', setup: 'none' },
  enabled: false,
  approved: true,
  prs: [],
  jobs: [],
  updated: 'u1',
}

function show(props: Partial<Parameters<typeof PRTriggerEditSheet>[0]> = {}) {
  const onClose = vi.fn()
  render(
    <PRTriggerEditSheet
      trigger={null}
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
const type = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } })
const save = () =>
  screen.queryByRole('button', { name: t('jobs.prTriggers.form.save') })
const risk = () => screen.getByTestId('pr-trigger-risk')

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  api.save.mockReset()
  api.byId.mockReset()
  api.base.mockReset()
  api.base.mockResolvedValue('trunk')
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('PRTriggerEditSheet', () => {
  it('adds a trigger: authors as logins, its base read, the run without bypass nor setup by default', async () => {
    api.save.mockResolvedValue(TRIGGER)
    const onClose = show()
    expect(
      screen.getByRole('dialog', { name: t('jobs.prTriggers.form.newTitle') }),
    ).toBeInTheDocument()
    expect(field('Prompt')).toHaveValue(DEFAULT_PR_PROMPT)
    expect(field('Add a job again when new commits are pushed')).toBeChecked()
    expect(field('Quiet minutes')).toHaveValue(10)
    expect(field('Rounds at most')).toHaveValue(5)
    // Whatever the mode: what the agent reads, runs and may find
    for (const key of [
      'jobs.prTriggers.form.riskReads',
      'jobs.prTriggers.form.riskRuns',
      'jobs.prTriggers.form.riskSecrets',
      'jobs.prTriggers.form.riskAuthors',
    ] as const)
      expect(risk()).toHaveTextContent(t(key))
    // No base before a workspace is picked; no setup without a worktree
    expect(field('Base branch')).toHaveValue('')
    expect(api.base).not.toHaveBeenCalled()
    expect(
      screen.queryByLabelText(t('jobs.schedules.form.setupLabel')),
    ).toBeNull()
    // Never bypass
    expect(
      screen.queryByRole('option', { name: t('chat.mode.bypass') }),
    ).toBeNull()
    type('Title', '  Team reviews ')
    fireEvent.change(field('Workspace'), { target: { value: 'w2' } })
    await act(async () => {})
    expect(api.base).toHaveBeenCalledWith('w2')
    expect(field('Base branch')).toHaveValue('trunk')
    type('Authors', '@alice, bob  ALICE,,')
    fireEvent.click(field('Take draft pull requests too'))
    type('Quiet minutes', '20')
    type('Rounds at most', '2')
    type('Prompt', 'Look at the tests')
    // Nor OpenCode's auto, which approves whatever its config does not deny
    fireEvent.change(field('Agent'), { target: { value: 'opencode' } })
    expect(
      screen.queryByRole('option', { name: t('chat.mode.opencodeAuto') }),
    ).toBeNull()
    fireEvent.change(field('Agent'), { target: { value: 'codex' } })
    expect(screen.queryByText(t('jobs.run.loosens'))).toBeNull()
    fireEvent.change(field('Permission mode'), {
      target: { value: 'workspace-write' },
    })
    expect(screen.getByText(t('jobs.run.loosens'))).toBeInTheDocument()
    type(t('jobs.schedules.form.branchLabel'), ' review ')
    expect(
      screen.getByText(
        t('jobs.prTriggers.form.branchHint', {
          example: 'review-pr42-r1-a1b2c3',
          base: 'trunk',
        }),
      ),
    ).toBeInTheDocument()
    expect(field(t('jobs.schedules.form.setupLabel'))).not.toBeChecked()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      {
        title: 'Team reviews',
        workspace: 'w2',
        authors: ['alice', 'bob'],
        base: 'trunk',
        drafts: true,
        rereview: true,
        quietMinutes: 20,
        maxRounds: 2,
        prompt: 'Look at the tests',
        run: {
          kind: 'codex',
          mode: 'workspace-write',
          branch: 'review',
          base: 'trunk',
          setup: 'none',
        },
      },
      { id: expect.stringMatching(/^[0-9a-f]{16}$/), again: false },
    )
    await act(async () => {})
    expect(onClose).toHaveBeenCalled()
  })

  it('sends the default mode as none, a tab without the setup', async () => {
    api.save.mockResolvedValue(TRIGGER)
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    await act(async () => {})
    type('Authors', 'alice')
    expect(
      screen.getByText(t('jobs.prTriggers.form.branchNone')),
    ).toBeInTheDocument()
    fireEvent.click(field('Add a job again when new commits are pushed'))
    // The rounds count only for a review again
    expect(field('Quiet minutes')).toBeDisabled()
    expect(field('Rounds at most')).toBeDisabled()
    fireEvent.click(save()!)
    expect(api.save.mock.calls[0][0]).toMatchObject({
      rereview: false,
      quietMinutes: 10,
      maxRounds: 5,
      run: { kind: 'claude', setup: 'none' },
    })
    expect(api.save.mock.calls[0][0].run).not.toHaveProperty('mode')
    await act(async () => {})
  })

  it('changes a trigger as read, its hidden workspace kept, and says why a save failed', async () => {
    api.save.mockRejectedValueOnce(
      new RequestError(
        400,
        'pr_trigger_invalid',
        'an author is a GitHub login',
      ),
    )
    const onClose = show({ trigger: TRIGGER })
    expect(
      screen.getByRole('dialog', { name: 'Edit Team reviews' }),
    ).toBeInTheDocument()
    expect(field('Workspace')).toHaveValue('w3')
    expect(field('Authors')).toHaveValue('alice, bob')
    expect(field('Take draft pull requests too')).toBeChecked()
    expect(field('Quiet minutes')).toHaveValue(30)
    expect(field('Rounds at most')).toHaveValue(3)
    expect(field('Agent')).toHaveValue('codex')
    expect(field('Permission mode')).toHaveValue('read-only')
    expect(field('Base branch')).toHaveValue('main')
    expect(field(t('jobs.schedules.form.branchLabel'))).toHaveValue('review')
    expect(field(t('jobs.schedules.form.setupLabel'))).not.toBeChecked()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({
        workspace: 'w3',
        base: 'main',
        enabled: false,
        run: {
          kind: 'codex',
          mode: 'read-only',
          branch: 'review',
          base: 'main',
          setup: 'none',
        },
      }),
      TRIGGER,
    )
    // Its base as saved: never read again
    expect(api.base).not.toHaveBeenCalled()
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Not valid: an author is a GitHub login',
    )
    expect(onClose).not.toHaveBeenCalled()
    api.save.mockRejectedValueOnce(
      new RequestError(400, 'pr_author_unknown', 'x'),
    )
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.pr_author_unknown'),
    )
  })

  it('starts an agent it does not know as Claude Code, and says why a new one was refused', async () => {
    api.save.mockRejectedValue(new RequestError(409, 'pr_trigger_changed', 'x'))
    show({
      trigger: {
        ...TRIGGER,
        run: { kind: 'aider' },
        quietMinutes: 0,
        maxRounds: 0,
      },
    })
    expect(field('Agent')).toHaveValue('claude')
    expect(field('Permission mode')).toHaveValue('default')
    expect(field('Quiet minutes')).toHaveValue(10)
    expect(field('Rounds at most')).toHaveValue(5)
    // Not read again: the refusal is told as it is
    api.byId.mockReturnValue(undefined)
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.pr_trigger_changed'),
    )
  })

  it('keeps the repository of a trigger open nowhere, with no workspace picked', async () => {
    api.save.mockResolvedValue(TRIGGER)
    show({ trigger: { ...TRIGGER, workspace: undefined } })
    expect(field('Workspace')).toHaveValue('')
    expect(
      screen.getByRole('option', { name: 'Keep api (not open now)' }),
    ).toBeInTheDocument()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({ workspace: '' }),
      expect.objectContaining({ id: 'r1' }),
    )
    await act(async () => {})
  })

  it('keeps the repository when its workspace closes while editing', () => {
    const props = {
      trigger: { ...TRIGGER, workspace: 'w1' },
      canGrant: true,
      readOnly: false,
      onClose: vi.fn(),
    }
    const view = render(
      <PRTriggerEditSheet {...props} groups={GROUPS} named={NAMED} />,
    )
    expect(field('Workspace')).toHaveValue('w1')
    expect(
      screen.queryByRole('option', { name: 'Keep api (not open now)' }),
    ).toBeNull()
    const open = GROUPS.filter((g) => g.id !== 'w1')
    view.rerender(<PRTriggerEditSheet {...props} groups={open} named={open} />)
    expect(field('Workspace')).toHaveValue('')
    expect(
      screen.getByRole('option', { name: 'Keep api (not open now)' }),
    ).toBeInTheDocument()
  })

  it('refuses before sending: no workspace, no or too many authors, rounds out of bounds, no base', async () => {
    let done: (v: PRTrigger) => void = () => {}
    api.save.mockReturnValue(
      new Promise((r) => {
        done = r
      }),
    )
    // The default branch could not be read: the base stays to type
    api.base.mockRejectedValue(new RequestError(503, 'gh_missing', 'x'))
    show()
    fireEvent.click(save()!)
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('jobs.prTriggers.form.noRepo'),
    )
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    await act(async () => {})
    expect(field('Base branch')).toHaveValue('')
    for (const authors of [
      ' , ',
      Array.from({ length: 51 }, (_, i) => `u${i}`).join(' '),
    ]) {
      type('Authors', authors)
      fireEvent.click(save()!)
      expect(screen.getByRole('alert')).toHaveTextContent(
        t('jobs.prTriggers.form.authorsInvalid'),
      )
    }
    type('Authors', 'alice')
    for (const [quiet, rounds] of [
      ['0', '5'],
      ['1441', '5'],
      ['2.5', '5'],
      ['10', '21'],
      ['10', ''],
    ]) {
      type('Quiet minutes', quiet)
      type('Rounds at most', rounds)
      fireEvent.click(save()!)
      expect(screen.getByRole('alert')).toHaveTextContent(
        t('jobs.prTriggers.form.roundsInvalid'),
      )
    }
    type('Quiet minutes', '1440')
    type('Rounds at most', '20')
    type('Base branch', '  ')
    fireEvent.click(save()!)
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('jobs.prTriggers.form.baseMissing'),
    )
    expect(api.save).not.toHaveBeenCalled()
    type('Base branch', 'main')
    fireEvent.click(save()!)
    expect(save()).toBeDisabled()
    fireEvent.submit(save()!.closest('form')!)
    expect(api.save).toHaveBeenCalledTimes(1)
    await act(async () => done(TRIGGER))
  })

  it('saves with rereview off whatever its disabled counts hold: an invalid one takes its default', async () => {
    api.save.mockResolvedValue(TRIGGER)
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    await act(async () => {})
    type('Authors', 'alice')
    type('Quiet minutes', '')
    type('Rounds at most', '0')
    fireEvent.click(field(t('jobs.prTriggers.form.rereview')))
    expect(field('Quiet minutes')).toBeDisabled()
    await act(async () => {
      fireEvent.click(save()!)
    })
    expect(screen.queryByRole('alert')).toBeNull()
    expect(api.save).toHaveBeenCalledTimes(1)
    expect(api.save.mock.calls[0][0]).toMatchObject({
      rereview: false,
      quietMinutes: 10,
      maxRounds: 5,
    })
  })

  it('keeps the draft when the trigger changed meanwhile, shows it as it is now, and saves over it once asked', async () => {
    const now = {
      ...TRIGGER,
      title: 'Reviews',
      authors: [{ id: 103, login: 'carol' }],
      enabled: true,
      updated: 'u2',
    }
    api.byId.mockReturnValue(now)
    api.save
      .mockRejectedValueOnce(new RequestError(409, 'pr_trigger_changed', 'x'))
      .mockResolvedValueOnce(now)
    const onClose = show({ trigger: TRIGGER })
    type('Title', 'Mine')
    fireEvent.click(save()!)
    await act(async () => {})
    expect(api.byId).toHaveBeenCalledWith('r1')
    const alert = screen.getByRole('alert')
    expect(alert).toHaveTextContent(t('jobs.prTriggers.form.changed'))
    expect(alert).toHaveTextContent('Reviews · @carol · on')
    expect(field('Title')).toHaveValue('Mine')
    fireEvent.click(
      screen.getByRole('button', {
        name: t('jobs.prTriggers.form.changedReplace'),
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

  it('tells a stale refusal plainly when the trigger read again is the same, or off', async () => {
    api.byId.mockReturnValue(TRIGGER)
    api.save.mockRejectedValue(new RequestError(409, 'pr_trigger_changed', 'x'))
    show({ trigger: TRIGGER })
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.pr_trigger_changed'),
    )
    api.byId.mockReturnValue({ ...TRIGGER, updated: 'u3' })
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('jobs.prTriggers.form.changedOff'),
    )
  })

  it('keeps one id for every try, and changes what an earlier one saved', async () => {
    api.save
      .mockRejectedValueOnce(new UnansweredSave(false))
      .mockRejectedValueOnce(new UnansweredSave(true))
      .mockRejectedValueOnce(new RequestError(409, 'pr_trigger_changed', 'x'))
      .mockResolvedValueOnce(TRIGGER)
    const onClose = show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    await act(async () => {})
    type('Authors', 'alice')
    const submit = async () => {
      fireEvent.click(save()!)
      await act(async () => {})
    }
    await submit()
    expect(screen.getByRole('alert')).toHaveTextContent(t('jobs.save.unknown'))
    await submit()
    expect(screen.getByRole('alert')).toHaveTextContent(t('jobs.save.missing'))
    const now = { ...TRIGGER, title: 'First draft' }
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
        <PRTriggerEditSheet
          trigger={null}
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
        t('jobs.prTriggers.form.onMachine', {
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
    for (const end of [() => done(TRIGGER), () => fail(new Error('x'))]) {
      const view = render(
        <PRTriggerEditSheet
          trigger={TRIGGER}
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

  it('resets a mode the new agent lacks for a trigger', () => {
    show()
    fireEvent.change(field('Permission mode'), { target: { value: 'plan' } })
    fireEvent.change(field('Agent'), { target: { value: 'codex' } })
    expect(field('Permission mode')).toHaveValue('default')
    // Claude Code's auto is not OpenCode's, which a trigger never runs in
    fireEvent.change(field('Agent'), { target: { value: 'claude' } })
    fireEvent.change(field('Permission mode'), { target: { value: 'auto' } })
    expect(field('Permission mode')).toHaveValue('auto')
    fireEvent.change(field('Agent'), { target: { value: 'opencode' } })
    expect(field('Permission mode')).toHaveValue('default')
  })

  it('inserts a variable where the cursor is and previews the prompt filled in', () => {
    show()
    const area = field('Prompt') as HTMLTextAreaElement
    type('Prompt', 'Review  now')
    area.setSelectionRange(7, 7)
    const raf = vi
      .spyOn(window, 'requestAnimationFrame')
      .mockImplementation((cb) => {
        cb(0)
        return 0
      })
    fireEvent.click(
      screen.getByRole('button', {
        name: t('jobs.prTriggers.form.insertVar', { name: '{pr}' }),
      }),
    )
    expect(area).toHaveValue('Review {pr} now')
    expect(raf).toHaveBeenCalled()
    const vars = screen.getByRole('list', {
      name: t('jobs.prTriggers.form.vars'),
    })
    expect(vars).toHaveTextContent(t('jobs.prTriggers.form.var.url'))
    type('Prompt', '{{x}} {author} {base} {round} {head7} {repo} {url}')
    const preview = screen.getByRole('region', {
      name: t('jobs.prTriggers.form.preview'),
    })
    expect(preview).toHaveTextContent(
      '{x} octocat main 1 3f9c2a1 octo-org/app https://github.com/octo-org/app/pull/42',
    )
    // No base typed yet: the example names main
    type(t('jobs.schedules.form.branchLabel'), 'b')
    expect(
      screen.getByText(
        t('jobs.prTriggers.form.branchHint', {
          example: 'b-pr42-r1-a1b2c3',
          base: 'main',
        }),
      ),
    ).toBeInTheDocument()
  })

  it('refuses a variable it does not have, or a lone brace, before saving', () => {
    show()
    for (const prompt of ['Review {title}', 'Review } it', 'Review {pr']) {
      type('Prompt', prompt)
      expect(screen.getByRole('alert')).toHaveTextContent(
        t('errors.pr_trigger_placeholder'),
      )
      expect(field('Prompt')).toHaveAttribute('aria-invalid', 'true')
      expect(save()).toBeDisabled()
      fireEvent.submit(save()!.closest('form')!)
      expect(api.save).not.toHaveBeenCalled()
      expect(
        screen.queryByRole('region', {
          name: t('jobs.prTriggers.form.preview'),
        }),
      ).toBeNull()
    }
  })

  it('warns once the setup is on, and saves it', async () => {
    api.save.mockResolvedValue(TRIGGER)
    show({ trigger: { ...TRIGGER, run: { ...TRIGGER.run, setup: 'full' } } })
    expect(field(t('jobs.schedules.form.setupLabel'))).toBeChecked()
    expect(
      screen.getByText(t('jobs.prTriggers.form.setupRisk')),
    ).toBeInTheDocument()
    fireEvent.click(save()!)
    expect(api.save.mock.calls[0][0].run).toMatchObject({ setup: 'full' })
    await act(async () => {})
    fireEvent.click(field(t('jobs.schedules.form.setupLabel')))
    expect(screen.queryByText(t('jobs.prTriggers.form.setupRisk'))).toBeNull()
  })

  it('keeps a base the user typed, and drops a default read for a workspace left', async () => {
    let answer: (b: string) => void = () => {}
    api.base.mockReturnValueOnce(
      new Promise((r) => {
        answer = r
      }),
    )
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    fireEvent.change(field('Workspace'), { target: { value: 'w2' } })
    await act(async () => {})
    expect(field('Base branch')).toHaveValue('trunk')
    await act(async () => answer('stale'))
    expect(field('Base branch')).toHaveValue('trunk')
    type('Base branch', 'release')
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    await act(async () => {})
    expect(field('Base branch')).toHaveValue('release')
    expect(api.base).toHaveBeenCalledTimes(2)
  })

  it("drops the last workspace's default base when the next one's cannot be read", async () => {
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    await act(async () => {})
    expect(field('Base branch')).toHaveValue('trunk')
    api.base.mockRejectedValueOnce(new RequestError(503, 'gh_missing', 'x'))
    fireEvent.change(field('Workspace'), { target: { value: 'w2' } })
    await act(async () => {})
    expect(field('Base branch')).toHaveValue('')
  })

  it("shows Termote's preamble of the trigger's jobs, read only", () => {
    show({
      preamble: {
        text: 'No one is at the screen.\nNever post.',
        v: 2,
        system: ['claude'],
      },
    })
    expect(
      screen.getByText(t('jobs.preamble.title', { v: 2 })),
    ).toBeInTheDocument()
    expect(screen.getByText(/Never post\./, { selector: 'pre' })).toBeTruthy()
  })

  it('marks the lines an agent may run as a shell command', () => {
    show()
    type('Prompt', 'Review\n  !rm -rf build\n!make')
    const bang = screen.getByText(t('jobs.run.bangLines', { count: 2 }))
    expect(bang.nextElementSibling).toHaveTextContent('!rm -rf build !make')
    // The preview shows the prompt too, the lines as they are
    expect(
      screen.getByRole('region', { name: t('jobs.prTriggers.form.preview') }),
    ).toHaveTextContent('!rm -rf build')
  })

  it.each([
    [false, false, 'jobs.prTriggers.userOnly'],
    [true, true, 'jobs.prTriggers.readOnly'],
  ] as const)(
    'reads only (canGrant %s, readOnly %s)',
    (canGrant, readOnly, key) => {
      show({ trigger: TRIGGER, canGrant, readOnly })
      expect(save()).toBeNull()
      expect(screen.getByText(t(key))).toBeInTheDocument()
      fireEvent.submit(field('Title').closest('form')!)
      expect(api.save).not.toHaveBeenCalled()
    },
  )

  it('closes on Cancel', () => {
    const onClose = show()
    fireEvent.click(screen.getByRole('button', { name: t('common.cancel') }))
    expect(onClose).toHaveBeenCalled()
  })
})

describe('parseLogins', () => {
  it("splits on commas and spaces, drops an '@', keeps each once", () => {
    expect(parseLogins(' @alice,bob\n Alice @ ,,carol-1 ')).toEqual([
      'alice',
      'bob',
      'carol-1',
    ])
    expect(parseLogins('')).toEqual([])
  })
})

describe('prTriggerErrorText', () => {
  it("uses the code's sentence when the server gave no reason", () => {
    expect(
      prTriggerErrorText(new RequestError(400, 'pr_trigger_invalid', ''), t),
    ).toBe(t('errors.pr_trigger_invalid'))
    expect(prTriggerErrorText('x', t)).toBe(t('jobs.prTriggers.failed'))
  })
})
