import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  save: vi.fn(),
  byId: vi.fn(),
}))
vi.mock('../hooks/use-pr-triggers', () => ({
  savePRTrigger: (...a: unknown[]) => api.save(...a),
  prTriggerById: (...a: unknown[]) => api.byId(...a),
}))

import { type PRTrigger, RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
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
  drafts: true,
  rereview: true,
  quietMinutes: 30,
  maxRounds: 3,
  prompt: 'Review it',
  run: { kind: 'codex', mode: 'read-only', setup: 'none', postReview: 'post' },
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
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('PRTriggerEditSheet', () => {
  it('adds a trigger: authors as logins, the run without bypass, a draft by default', async () => {
    api.save.mockResolvedValue(TRIGGER)
    const onClose = show()
    expect(
      screen.getByRole('dialog', { name: t('jobs.prTriggers.form.newTitle') }),
    ).toBeInTheDocument()
    expect(field('Prompt')).toHaveValue(DEFAULT_PR_PROMPT)
    expect(field('Review again when new commits are pushed')).toBeChecked()
    expect(field('Quiet minutes')).toHaveValue(10)
    expect(field('Rounds at most')).toHaveValue(5)
    // Whatever the mode: the author's code runs, outsiders' comments come in
    expect(risk()).toHaveTextContent(t('jobs.prTriggers.form.risk'))
    expect(risk()).toHaveTextContent(t('jobs.prTriggers.form.riskDraft'))
    expect(risk()).not.toHaveTextContent(t('jobs.prTriggers.form.riskPost'))
    // Never bypass
    expect(
      screen.queryByRole('option', { name: t('chat.mode.bypass') }),
    ).toBeNull()
    type('Title', '  Team reviews ')
    fireEvent.change(field('Workspace'), { target: { value: 'w2' } })
    type('Authors', '@alice, bob  ALICE,,')
    fireEvent.click(field('Review draft pull requests too'))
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
    fireEvent.click(field(t('jobs.prTriggers.form.postAgent')))
    expect(risk()).toHaveTextContent(t('jobs.prTriggers.form.riskPost'))
    expect(risk()).toHaveTextContent(t('jobs.prTriggers.form.risk'))
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      {
        title: 'Team reviews',
        workspace: 'w2',
        authors: ['alice', 'bob'],
        drafts: true,
        rereview: true,
        quietMinutes: 20,
        maxRounds: 2,
        prompt: 'Look at the tests',
        run: { kind: 'codex', mode: 'workspace-write', postReview: 'post' },
      },
      undefined,
    )
    await act(async () => {})
    expect(onClose).toHaveBeenCalled()
  })

  it('sends the default mode as none, and a draft once chosen again', async () => {
    api.save.mockResolvedValue(TRIGGER)
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    type('Authors', 'alice')
    fireEvent.click(field(t('jobs.prTriggers.form.postAgent')))
    fireEvent.click(field(t('jobs.prTriggers.form.postDraft')))
    fireEvent.click(field('Review again when new commits are pushed'))
    // The rounds count only for a review again
    expect(field('Quiet minutes')).toBeDisabled()
    expect(field('Rounds at most')).toBeDisabled()
    fireEvent.click(save()!)
    expect(api.save.mock.calls[0][0]).toMatchObject({
      rereview: false,
      quietMinutes: 10,
      maxRounds: 5,
      run: { kind: 'claude', postReview: 'draft' },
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
    expect(field('Review draft pull requests too')).toBeChecked()
    expect(field('Quiet minutes')).toHaveValue(30)
    expect(field('Rounds at most')).toHaveValue(3)
    expect(field('Agent')).toHaveValue('codex')
    expect(field('Permission mode')).toHaveValue('read-only')
    expect(field(t('jobs.prTriggers.form.postAgent'))).toBeChecked()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({
        workspace: 'w3',
        enabled: false,
        run: { kind: 'codex', mode: 'read-only', postReview: 'post' },
      }),
      TRIGGER,
    )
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
    expect(field(t('jobs.prTriggers.form.postDraft'))).toBeChecked()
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

  it('refuses before sending: no workspace, no or too many authors, rounds out of bounds', async () => {
    let done: (v: PRTrigger) => void = () => {}
    api.save.mockReturnValue(
      new Promise((r) => {
        done = r
      }),
    )
    show()
    fireEvent.click(save()!)
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('jobs.prTriggers.form.noRepo'),
    )
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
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
    expect(api.save).not.toHaveBeenCalled()
    type('Quiet minutes', '1440')
    type('Rounds at most', '20')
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

  it('resets a mode the new agent lacks for a review', () => {
    show()
    fireEvent.change(field('Permission mode'), { target: { value: 'plan' } })
    fireEvent.change(field('Agent'), { target: { value: 'codex' } })
    expect(field('Permission mode')).toHaveValue('default')
    // Claude Code's auto is not OpenCode's, which a review never runs in
    fireEvent.change(field('Agent'), { target: { value: 'claude' } })
    fireEvent.change(field('Permission mode'), { target: { value: 'auto' } })
    expect(field('Permission mode')).toHaveValue('auto')
    fireEvent.change(field('Agent'), { target: { value: 'opencode' } })
    expect(field('Permission mode')).toHaveValue('default')
  })

  it('marks the lines an agent may run as a shell command', () => {
    show()
    type('Prompt', 'Review\n  !rm -rf build\n!make')
    expect(
      screen.getByText(t('jobs.run.bangLines', { count: 2 })),
    ).toBeInTheDocument()
    expect(
      screen.getByText(/!rm -rf build/, { selector: 'pre' }),
    ).toHaveTextContent('!make')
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
