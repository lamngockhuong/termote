import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { PRTriggersState } from '../hooks/use-pr-triggers'

const store = vi.hoisted(() => ({
  state: {} as PRTriggersState,
  enable: vi.fn(),
  remove: vi.fn(),
  dismiss: vi.fn(),
  sheet: [] as unknown[],
}))
vi.mock('../hooks/use-pr-triggers', () => ({
  usePRTriggers: () => store.state,
  enablePRTrigger: (...a: unknown[]) => store.enable(...a),
  removePRTrigger: (...a: unknown[]) => store.remove(...a),
  dismissLegacyTriggers: () => store.dismiss(),
}))
vi.mock('./pr-trigger-edit-sheet', async (orig) => ({
  ...(await orig<typeof import('./pr-trigger-edit-sheet')>()),
  PRTriggerEditSheet: (p: { onClose: () => void }) => {
    store.sheet.push(p)
    return (
      <button type="button" onClick={p.onClose}>
        sheet-stub
      </button>
    )
  },
}))

import { type PRTrigger, RequestError } from '../hooks/use-mux-api'
import { formatDateTime } from '../i18n/format'
import { tFor } from '../i18n/i18n-context'
import { OverviewPRTriggers } from './overview-pr-triggers'

const t = tFor('en')

const GROUPS = [
  { id: 'w1', name: 'acme-api' },
  { id: 'w2', name: 'web' },
]

const trigger = (over: Partial<PRTrigger> = {}): PRTrigger => ({
  id: 'r1',
  title: 'Team reviews',
  repoLabel: 'acme-api',
  workspace: 'w1',
  ghRepo: 'github.com/acme/api',
  authors: [
    { id: 101, login: 'alice' },
    { id: 102, login: 'dependabot', bot: true },
  ],
  base: 'main',
  drafts: false,
  rereview: true,
  quietMinutes: 10,
  maxRounds: 5,
  prompt: 'Review it',
  run: { kind: 'claude', setup: 'none' },
  enabled: true,
  approved: true,
  lastPoll: '2026-12-19T02:00:00Z',
  prs: [],
  jobs: [],
  updated: 'u1',
  ...over,
})

function loaded(over: Partial<PRTriggersState> = {}): PRTriggersState {
  return {
    triggers: [trigger()],
    readOnly: false,
    canGrant: true,
    legacyDropped: false,
    loaded: true,
    error: false,
    unavailable: false,
    outdated: false,
    ...over,
  }
}

function show(
  over: Partial<PRTriggersState> = {},
  props: Partial<Parameters<typeof OverviewPRTriggers>[0]> = {},
) {
  store.state = loaded(over)
  const onOpenJob = vi.fn()
  const view = render(
    <OverviewPRTriggers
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
  store.enable.mockReset()
  store.remove.mockReset()
  store.dismiss.mockReset()
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
})

describe('OverviewPRTriggers', () => {
  it.each([{ unavailable: true }, { loaded: false }])(
    'shows nothing while not read or unavailable (%o)',
    (over) => {
      const { container } = show(over)
      expect(container).toBeEmptyDOMElement()
    },
  )

  it('says the first read failed, with nothing to do yet', () => {
    show({ loaded: false, error: true })
    const region = screen.getByRole('region', {
      name: t('jobs.prTriggers.title'),
    })
    expect(within(region).getByRole('status')).toHaveTextContent(
      t('jobs.prTriggers.readFailed'),
    )
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('lists a trigger: its repository, authors, agent and last read', () => {
    show({
      triggers: [
        trigger({
          base: 'release/2',
          run: {
            kind: 'codex',
            mode: 'read-only',
            branch: 'review',
            base: 'release/2',
            setup: 'none',
          },
        }),
      ],
    })
    const row = item('Team reviews')
    expect(row).toHaveTextContent('acme-api · github.com/acme/api')
    expect(row).toHaveTextContent('Authors: @alice, @dependabot')
    expect(row).toHaveTextContent(
      'Into release/2 · Codex, mode read-only · review',
    )
    expect(row).toHaveTextContent(
      t('jobs.prTriggers.lastPoll', {
        time: formatDateTime(Date.parse('2026-12-19T02:00:00Z'), 'en'),
      }),
    )
    expect(
      within(row).getByRole('switch', {
        name: 'Add jobs for the pull requests of Team reviews',
      }),
    ).toBeChecked()
  })

  it('says a trigger is off or not read yet, the failed read and what holds it back', () => {
    show({
      triggers: [
        trigger({
          id: 'r1',
          enabled: false,
          workspace: undefined,
          ghRepo: undefined,
          approved: false,
          unsupported: true,
          loosens: true,
          run: { kind: 'claude', mode: 'auto' },
        }),
        trigger({
          id: 'r2',
          title: 'Bots',
          lastPoll: undefined,
          error: 'ci_gh_missing',
        }),
      ],
    })
    const row = item('Team reviews')
    expect(row).toHaveTextContent(t('jobs.prTriggers.off'))
    expect(row).not.toHaveTextContent('github.com')
    // In a tab: no branch named
    expect(row).toHaveTextContent('Into main · Claude Code, mode auto')
    expect(row).not.toHaveTextContent('mode auto ·')
    expect(row).toHaveTextContent(
      t('jobs.prTriggers.repoClosed', { repo: 'acme-api' }),
    )
    expect(row).toHaveTextContent(t('jobs.prTriggers.unapproved'))
    expect(row).toHaveTextContent(t('jobs.prTriggers.unsupported'))
    expect(row).toHaveTextContent(t('jobs.prTriggers.loosens'))
    expect(within(row).getByRole('switch')).toBeEnabled()
    const bots = item('Bots')
    expect(bots).toHaveTextContent(t('jobs.prTriggers.notPolled'))
    expect(within(bots).getByRole('status')).toHaveTextContent(
      t('jobs.prTriggers.error', { reason: t('errors.ci_gh_missing') }),
    )
    // A code this version does not know is the generic failure
    cleanup()
    show({ triggers: [trigger({ error: 'brand_new' })] })
    expect(within(item('Team reviews')).getByRole('status')).toHaveTextContent(
      t('errors.unknown'),
    )
  })

  it('lists the pull requests it reviews, and opens their jobs', () => {
    const { onOpenJob } = show({
      triggers: [
        trigger({
          prs: [
            {
              number: 9,
              round: 2,
              head: 'abcdef012345',
              job: 'j9',
              jobTitle: 'Review #9 (round 2)',
              jobState: 'active',
            },
            {
              number: 8,
              round: 1,
              head: '0123456789ab',
              job: 'j8',
              jobTitle: 'Review #8',
              jobState: 'shelved' as never,
            },
            {
              number: 7,
              round: 1,
              head: '111111111111',
              job: 'j7',
              waiting: true,
            },
            { number: 6, round: 1, head: '222222222222', job: 'j6' },
            {
              number: 5,
              round: 1,
              head: '333333333333',
              job: 'j5',
              jobTitle: 'Review #5',
            },
          ],
        }),
      ],
    })
    const list = screen.getByRole('list', {
      name: 'Pull requests Team reviews added jobs for',
    })
    const prs = within(list).getAllByRole('listitem')
    expect(prs[0]).toHaveTextContent(
      `#9, round 2abcdef012345·Review #9 (round 2)· ${t('jobs.state.active')}`,
    )
    // A state this version does not know reads as To do
    expect(prs[1]).toHaveTextContent(
      `#80123456789ab·Review #8· ${t('jobs.state.todo')}`,
    )
    expect(prs[2]).toHaveTextContent(t('jobs.prTriggers.waiting'))
    expect(prs[3]).toHaveTextContent(t('jobs.prTriggers.jobGone'))
    expect(prs[4]).toHaveTextContent('Review #5')
    expect(prs[4]).not.toHaveTextContent(t('jobs.state.todo'))
    fireEvent.click(within(list).getByRole('button', { name: 'Review #8' }))
    expect(onOpenJob).toHaveBeenCalledWith('j8')
  })

  it('names the jobs without links where they cannot be opened', () => {
    show(
      {
        triggers: [
          trigger({
            prs: [
              {
                number: 8,
                round: 1,
                head: '0123456789ab',
                job: 'j8',
                jobTitle: 'Review #8',
              },
            ],
          }),
        ],
      },
      { onOpenJob: undefined },
    )
    expect(screen.getByText('Review #8')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Review #8' })).toBeNull()
  })

  it('leaves out the triggers of workspaces hidden here', () => {
    show({}, { hiddenGroupIds: new Set(['w1']) })
    expect(screen.queryByText('Team reviews')).toBeNull()
    expect(screen.getByText(t('jobs.prTriggers.none'))).toBeInTheDocument()
  })

  it('turns a trigger on and off, and says why it could not', async () => {
    store.enable.mockResolvedValueOnce(trigger({ enabled: false }))
    show()
    fireEvent.click(screen.getByRole('switch'))
    expect(store.enable).toHaveBeenCalledWith(store.state.triggers[0], false)
    await act(async () => {})
    store.enable.mockRejectedValueOnce(
      new RequestError(
        400,
        'pr_trigger_invalid',
        'a trigger names 1 to 50 authors',
      ),
    )
    fireEvent.click(screen.getByRole('switch'))
    await act(async () => {})
    expect(within(item('Team reviews')).getByRole('alert')).toHaveTextContent(
      'Not valid: a trigger names 1 to 50 authors',
    )
    store.enable.mockRejectedValueOnce(new Error('offline'))
    fireEvent.click(screen.getByRole('switch'))
    await act(async () => {})
    expect(within(item('Team reviews')).getByRole('alert')).toHaveTextContent(
      t('jobs.prTriggers.failed'),
    )
  })

  it('opens the editor on a new trigger and on one listed', () => {
    show({ preamble: { text: 'No one is at the screen.', v: 1, system: [] } })
    fireEvent.click(
      screen.getByRole('button', { name: t('jobs.prTriggers.new') }),
    )
    expect(store.sheet.at(-1)).toMatchObject({
      trigger: null,
      canGrant: true,
      readOnly: false,
      preamble: { text: 'No one is at the screen.', v: 1, system: [] },
    })
    fireEvent.click(screen.getByRole('button', { name: 'sheet-stub' }))
    expect(screen.queryByRole('button', { name: 'sheet-stub' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Edit Team reviews' }))
    expect(store.sheet.at(-1)).toMatchObject({
      trigger: store.state.triggers[0],
    })
  })

  it('deletes a trigger once confirmed', async () => {
    store.remove.mockResolvedValueOnce(undefined)
    show()
    fireEvent.click(screen.getByRole('button', { name: 'Delete Team reviews' }))
    const dialog = screen.getByRole('dialog', {
      name: 'Delete the trigger Team reviews?',
    })
    expect(dialog).toHaveTextContent(t('jobs.prTriggers.deleteBody'))
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(store.remove).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Delete Team reviews' }))
    fireEvent.click(
      within(
        screen.getByRole('dialog', {
          name: 'Delete the trigger Team reviews?',
        }),
      ).getByRole('button', { name: t('jobs.prTriggers.delete') }),
    )
    expect(store.remove).toHaveBeenCalledWith(store.state.triggers[0])
    await act(async () => {})
  })

  it('reads only for a newer ledger, and tells a browser that may not save', () => {
    show({ readOnly: true })
    expect(screen.getByText(t('jobs.prTriggers.readOnly'))).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: t('jobs.prTriggers.new') }),
    ).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Edit Team reviews' }),
    ).toBeNull()
    expect(screen.getByRole('switch')).toBeDisabled()
    cleanup()
    show({ canGrant: false, error: true })
    expect(screen.getByText(t('jobs.prTriggers.userOnly'))).toBeInTheDocument()
    expect(
      screen.getByText(t('jobs.prTriggers.readFailed')),
    ).toBeInTheDocument()
    expect(screen.getByRole('switch')).toBeDisabled()
    // It may still be edited to read it, and deleted
    expect(
      screen.getByRole('button', { name: 'Edit Team reviews' }),
    ).toBeEnabled()
  })

  it('says triggers of the older kind were dropped until dismissed, and why a dismissal failed', async () => {
    store.dismiss
      .mockRejectedValueOnce(new RequestError(403, 'view_only', 'x'))
      .mockResolvedValueOnce(undefined)
    show({ legacyDropped: true })
    expect(
      screen.getByText(t('jobs.prTriggers.legacyDropped')),
    ).toBeInTheDocument()
    const dismiss = screen.getByRole('button', {
      name: t('jobs.prTriggers.legacyDismiss'),
    })
    fireEvent.click(dismiss)
    await act(async () => {})
    expect(store.dismiss).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('alert')).toHaveTextContent(t('errors.view_only'))
    fireEvent.click(dismiss)
    await act(async () => {})
    expect(store.dismiss).toHaveBeenCalledTimes(2)
    expect(screen.queryByRole('alert')).toBeNull()
    // Read only: the note stays, without the button
    cleanup()
    show({ legacyDropped: true, readOnly: true })
    expect(
      screen.getByText(t('jobs.prTriggers.legacyDropped')),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', {
        name: t('jobs.prTriggers.legacyDismiss'),
      }),
    ).toBeNull()
  })
})
