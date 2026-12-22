import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reloadJobs, resetJobs, useJobs } from '../hooks/use-jobs'
import { type Ask, RequestError } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
import { OverviewAsks } from './overview-asks'

const api = vi.hoisted(() => ({
  fetchAsks: vi.fn(),
  answerAsk: vi.fn(),
  dismissAsk: vi.fn(),
  fetchAskFile: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchJobs: async () => ({
    jobs: [],
    readOnly: false,
    serverNow: '',
    canGrant: true,
    ciAvailable: false,
  }),
  fetchAsks: () => api.fetchAsks(),
  answerAsk: (id: string, a: unknown) => api.answerAsk(id, a),
  dismissAsk: (id: string, updated: string) => api.dismissAsk(id, updated),
  fetchAskFile: (id: string, path: string) => api.fetchAskFile(id, path),
}))
vi.mock('../hooks/use-agent-overview', () => ({
  followOverview: () => () => {},
}))
const nav = vi.hoisted(() => ({ openLink: vi.fn() }))
vi.mock('../hooks/use-agent-notifications', () => ({
  openLink: (hash: unknown, machine?: unknown) => nav.openLink(hash, machine),
}))

const NOW = Date.parse('2026-11-24T10:00:00Z')

const ask = (id: string, over: Partial<Ask> = {}): Ask => ({
  id,
  state: 'open',
  text: `question ${id}`,
  choices: ['Yes', 'No'],
  createdBy: 'pane',
  agent: { key: 'k', paneId: '%1', kind: 'claude', ref: 'web:claude' },
  created: '2026-11-24T09:55:00Z',
  updated: `${id}-1`,
  live: { status: 'running', paneId: '%1', ref: 'web:claude' },
  ...over,
})

function Harness({
  readOnly = false,
  onOpenJob,
  onOpenPane,
  hideable,
  collapsible,
  outdated,
}: {
  readOnly?: boolean
  onOpenJob?: (id: string) => void
  onOpenPane?: (id: string) => void
  hideable?: boolean
  collapsible?: boolean
  outdated?: boolean
}) {
  const s = useJobs()
  return (
    <OverviewAsks
      asks={s.asks}
      readOnly={readOnly || s.asksReadOnly}
      canReview={s.asksCanReview}
      now={NOW}
      onOpenJob={onOpenJob}
      openableJobs={new Set(['j1'])}
      onOpenPane={onOpenPane}
      openablePanes={new Set(['%1'])}
      hideable={hideable}
      collapsible={collapsible}
      outdated={outdated}
    />
  )
}

async function show(
  asks: Ask[],
  opts: {
    readOnly?: boolean
    listReadOnly?: boolean
    onOpenPane?: (id: string) => void
    hideable?: boolean
    collapsible?: boolean
    outdated?: boolean
    canReview?: boolean
  } = {},
  onOpenJob?: (id: string) => void,
) {
  api.fetchAsks.mockResolvedValue({
    asks,
    readOnly: opts.listReadOnly ?? false,
    canReview: opts.canReview ?? true,
  })
  const view = render(
    <Harness
      readOnly={opts.readOnly}
      onOpenJob={onOpenJob}
      onOpenPane={opts.onOpenPane}
      hideable={opts.hideable}
      collapsible={opts.collapsible}
      outdated={opts.outdated}
    />,
  )
  await act(() => reloadJobs())
  return view
}

const region = () => screen.getByRole('region', { name: /^Waiting on you/ })
const card = (id: string) => screen.getByRole('article', { name: id })
const refusal = (code: string) => new RequestError(409, code, code)

describe('OverviewAsks', () => {
  beforeEach(() => {
    resetJobs()
    for (const fn of Object.values(api)) fn.mockReset()
  })
  afterEach(() => resetJobs())

  it('shows the open asks only, with their id, pane, age and job', async () => {
    const onOpenJob = vi.fn()
    await show(
      [
        ask('Q1', { job: 'j1', jobTitle: 'Fix login' }),
        ask('Q2', { state: 'answered' }),
        ask('Q3', { job: 'j9', jobTitle: 'Gone job' }),
      ],
      {},
      onOpenJob,
    )
    expect(
      within(region())
        .getAllByRole('article')
        .map((a) => a.getAttribute('aria-label')),
    ).toEqual(['Q1', 'Q3'])
    const q1 = card('Q1')
    expect(within(q1).getByText('Asked from web:claude')).toBeVisible()
    expect(within(q1).getByText('5 min ago')).toBeVisible()
    fireEvent.click(within(q1).getByRole('button', { name: 'Fix login' }))
    expect(onOpenJob).toHaveBeenCalledWith('j1')
    // A job this plan does not hold is named, not offered
    expect(
      within(card('Q3')).queryByRole('button', { name: 'Gone job' }),
    ).toBeNull()
    expect(within(card('Q3')).getByText('Gone job')).toBeVisible()
  })

  it("names the machine of a machine's job and opens its plan there", async () => {
    const onOpenJob = vi.fn()
    nav.openLink.mockReset()
    await show(
      [
        ask('Q1', {
          job: 'j1',
          machine: '0123456789abcdef',
          machineLabel: 'Box',
        }),
      ],
      {},
      onOpenJob,
    )
    // j1 is a job of this server too: the ask is about the machine's
    const about = within(card('Q1')).getByRole('button', {
      name: 'About job j1 on Box',
    })
    fireEvent.click(about)
    expect(nav.openLink).toHaveBeenCalledWith(
      '#/overview?plan=1',
      '0123456789abcdef',
    )
    expect(onOpenJob).not.toHaveBeenCalled()
  })

  it('names a machine without a label by its id', async () => {
    nav.openLink.mockReset()
    await show([ask('Q1', { job: 'j1', machine: '0123456789abcdef' })])
    fireEvent.click(
      within(card('Q1')).getByRole('button', {
        name: 'About job j1 on 0123456789abcdef',
      }),
    )
    expect(nav.openLink).toHaveBeenCalledWith(
      '#/overview?plan=1',
      '0123456789abcdef',
    )
  })

  it('opens the pane an ask came from, while that pane still runs here', async () => {
    const onOpenPane = vi.fn()
    await show(
      [
        ask('Q1'),
        ask('Q2', {
          live: { status: 'gone', paneId: '%1', ref: 'web:claude' },
        }),
        ask('Q3', {
          live: { status: 'running', paneId: '%7', ref: 'other:claude' },
        }),
      ],
      { onOpenPane },
    )
    fireEvent.click(
      within(card('Q1')).getByRole('button', { name: 'Open pane web:claude' }),
    )
    expect(onOpenPane).toHaveBeenCalledWith('%1')
    // A closed pane, or one this page cannot open, is only named
    for (const [id, ref] of [
      ['Q2', 'web:claude'],
      ['Q3', 'other:claude'],
    ]) {
      expect(
        within(card(id)).queryByRole('button', { name: /^Open pane/ }),
      ).toBeNull()
      expect(within(card(id)).getByText(`Asked from ${ref}`)).toBeVisible()
    }
  })

  it('hides the cards for now, until a new ask arrives', async () => {
    await show([ask('Q1'), ask('Q2')], { hideable: true })
    fireEvent.click(
      within(region()).getByRole('button', { name: 'Hide for now' }),
    )
    expect(within(region()).queryByRole('article')).toBeNull()
    expect(within(region()).getByText('· 2')).toBeVisible()
    fireEvent.click(
      within(region()).getByRole('button', { name: 'Show 2 questions' }),
    )
    expect(within(region()).getAllByRole('article')).toHaveLength(2)

    fireEvent.click(
      within(region()).getByRole('button', { name: 'Hide for now' }),
    )
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q2'), ask('Q3')],
      readOnly: false,
    })
    await act(() => reloadJobs())
    expect(within(region()).getAllByRole('article')).toHaveLength(3)
  })

  it('stays hidden while the hidden asks are answered elsewhere', async () => {
    await show([ask('Q1'), ask('Q2')], { hideable: true })
    fireEvent.click(
      within(region()).getByRole('button', { name: 'Hide for now' }),
    )
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q2', { state: 'answered' })],
      readOnly: false,
    })
    await act(() => reloadJobs())
    expect(within(region()).queryByRole('article')).toBeNull()
    expect(
      within(region()).getByRole('button', { name: 'Show 1 question' }),
    ).toBeVisible()
  })

  it('folds all but the first ask, and folds again once one is left', async () => {
    await show([ask('Q1'), ask('Q2'), ask('Q3')], {
      collapsible: true,
      hideable: true,
    })
    expect(within(region()).getAllByRole('article')).toHaveLength(1)
    expect(within(region()).getByText('· 3')).toBeVisible()
    const more = within(region()).getByRole('button', {
      name: 'Show 2 more questions',
    })
    expect(more).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(more)
    expect(within(region()).getAllByRole('article')).toHaveLength(3)
    const less = within(region()).getByRole('button', {
      name: 'Show only the first',
    })
    expect(less).toHaveAttribute('aria-expanded', 'true')
    // Hidden: no fold toggle; shown again, still unfolded
    fireEvent.click(
      within(region()).getByRole('button', { name: 'Hide for now' }),
    )
    expect(
      within(region()).queryByRole('button', { name: 'Show only the first' }),
    ).toBeNull()
    fireEvent.click(
      within(region()).getByRole('button', { name: 'Show 3 questions' }),
    )
    expect(within(region()).getAllByRole('article')).toHaveLength(3)
    // One left: nothing to fold, and the next batch starts folded
    api.fetchAsks.mockResolvedValue({
      asks: [
        ask('Q1'),
        ask('Q2', { state: 'answered' }),
        ask('Q3', { state: 'answered' }),
      ],
      readOnly: false,
    })
    await act(() => reloadJobs())
    expect(
      within(region()).queryByRole('button', { name: /^Show / }),
    ).toBeNull()
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q4'), ask('Q5')],
      readOnly: false,
    })
    await act(() => reloadJobs())
    expect(within(region()).getAllByRole('article')).toHaveLength(1)
  })

  it('says the asks are out of date, with none to show', async () => {
    await show([], { outdated: true })
    expect(
      within(region()).getByText(/^Termote on this machine is too old/),
    ).toBeVisible()
  })

  it('offers no hiding unless asked to', async () => {
    await show([ask('Q1')])
    expect(
      within(region()).queryByRole('button', { name: 'Hide for now' }),
    ).toBeNull()
  })

  it('shows what the agent wrote as plain text, its unsafe characters marked', async () => {
    const { container } = await show([
      ask('Q1', {
        text: 'Pick <img src=x onerror=alert(1)> or ‮this\nsecond line https://example.com',
        choices: ['<b>bold</b>', 'a‮b'],
      }),
    ])
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('b')).toBeNull()
    expect(container.querySelector('a')).toBeNull()
    const text = within(card('Q1')).getByText(/Pick/)
    expect(text.textContent).toBe(
      'Pick <img src=x onerror=alert(1)> or ⟨U+202E⟩this\nsecond line https://example.com',
    )
    expect(text).toHaveClass('whitespace-pre-wrap', 'break-words')
    expect(text.textContent).not.toContain('‮')
    expect(
      within(card('Q1')).getByRole('button', { name: '<b>bold</b>' }),
    ).toBeVisible()
    expect(
      within(card('Q1')).getByRole('button', { name: 'a⟨U+202E⟩b' }),
    ).toBeVisible()
  })

  it('answers with a choice, the ask leaving once sent', async () => {
    await show([ask('Q1'), ask('Q2')])
    api.answerAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'answered', choice: 2 }),
      queued: false,
      recorded: true,
    })
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'No' }))
    })
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      choice: 2,
      updated: 'Q1-1',
    })
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    expect(card('Q2')).toBeVisible()
    expect(within(region()).getByRole('status')).toHaveTextContent('Sent')
  })

  it('answers with text, telling a queued answer, and locks the ask meanwhile', async () => {
    await show([ask('Q1')])
    let done = (_v: unknown) => {}
    api.answerAsk.mockReturnValue(new Promise((ok) => (done = ok)))
    const box = within(card('Q1')).getByRole('textbox', {
      name: 'Your answer to Q1',
    })
    const send = within(card('Q1')).getByRole('button', {
      name: 'Send the answer to Q1',
    })
    expect(send).toBeDisabled()
    fireEvent.change(box, { target: { value: 'use the\nsecond way' } })
    fireEvent.click(send)
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      text: 'use the\nsecond way',
      updated: 'Q1-1',
    })
    // Sending: every control of the ask is locked
    for (const b of within(card('Q1')).getAllByRole('button'))
      expect(b).toBeDisabled()
    expect(box).toBeDisabled()
    await act(async () => {
      done({
        ask: ask('Q1', { state: 'answered' }),
        queued: true,
        recorded: true,
      })
    })
    expect(screen.queryByRole('article')).toBeNull()
    // The note stays, though no ask is left
    expect(within(region()).getByRole('status')).toHaveTextContent(
      'Sent; the agent reads it when it is ready',
    )
  })

  it('tells a refusal under the ask, which stays', async () => {
    await show([ask('Q1')])
    api.answerAsk.mockRejectedValue(refusal('input_has_draft'))
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Yes' }))
    })
    expect(within(card('Q1')).getByRole('alert')).toHaveTextContent(
      "The terminal's input box already holds text; send or clear it there",
    )
    expect(
      within(card('Q1')).getByRole('button', { name: 'Yes' }),
    ).toBeEnabled()
    // Not a refusal: a sentence of its own
    api.answerAsk.mockRejectedValue(new Error('offline'))
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Yes' }))
    })
    expect(within(card('Q1')).getByRole('alert')).toHaveTextContent(
      'Could not send the answer',
    )
  })

  it('reads the asks again after one was answered elsewhere', async () => {
    await show([ask('Q1')])
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1', { state: 'answered', answeredBy: 'agent' })],
      readOnly: false,
    })
    api.answerAsk.mockRejectedValue(refusal('ask_closed'))
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Yes' }))
    })
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    expect(screen.queryByRole('region', { name: 'Waiting on you' })).toBeNull()
  })

  it('answers when the agent that asked is gone, the answer kept for later', async () => {
    await show([ask('Q1', { live: { status: 'gone' } })])
    expect(
      within(card('Q1')).getByText(
        'The agent that asked is no longer running; an answer is kept for it if its conversation comes back to that pane',
      ),
    ).toBeVisible()
    api.answerAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'answered', delivery: 'pending' }),
      queued: false,
      recorded: true,
      delivered: false,
    })
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Yes' }))
    })
    expect(within(region()).getByRole('status')).toHaveTextContent(
      'Answer kept; it is typed in for the agent once it is at rest',
    )
    // Listed as on its way until the server typed it in
    expect(screen.getByTestId('ask-delivery')).toHaveTextContent(
      'Q1 answered; typed in once the agent is at rest',
    )
  })

  it("says when the dismissal of a gone agent's question is told", async () => {
    await show([ask('Q1', { live: { status: 'gone' } })])
    fireEvent.click(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    )
    expect(
      within(card('Q1')).getByText(
        'Dismiss Q1? The agent that asked is no longer running; it is told if its conversation comes back.',
      ),
    ).toBeVisible()
  })

  it('lists the answers the server could not type in, never a delivered one', async () => {
    await show([
      ask('Q1', { state: 'answered', delivery: 'undeliverable' }),
      ask('Q2', { state: 'dismissed', delivery: 'pending' }),
      ask('Q3', { state: 'answered', delivery: 'delivered' }),
      ask('Q4', { state: 'dismissed', delivery: 'undeliverable' }),
    ])
    expect(screen.queryByRole('article')).toBeNull()
    expect(
      screen.getAllByTestId('ask-delivery').map((li) => li.textContent),
    ).toEqual([
      'Q1 answered, but it could not be typed in for the agent; tell it in its terminal',
      'Q2 dismissed; the agent is told once it is at rest',
    ])
  })

  it('shows a review: its files read only, Approve, or Request changes with a note', async () => {
    api.fetchAskFile.mockResolvedValue({
      kind: 'text',
      text: 'plan body',
      size: 9,
    })
    await show([
      ask('Q1', {
        kind: 'review',
        text: 'Review these files.',
        files: ['docs/notes.txt', 'img/a.png'],
        choices: ['Approve', 'Request changes'],
      }),
    ])
    const files = within(card('Q1')).getByRole('list', {
      name: 'Files to review for Q1',
    })
    // No free answer box, no choice buttons of its own
    expect(
      within(card('Q1')).queryByRole('textbox', { name: 'Your answer to Q1' }),
    ).toBeNull()
    await act(async () => {
      fireEvent.click(
        within(files).getByRole('button', { name: 'docs/notes.txt' }),
      )
    })
    expect(api.fetchAskFile).toHaveBeenCalledWith('Q1', 'docs/notes.txt')
    expect(screen.getByTestId('review-ask-file')).toHaveTextContent('plan body')
    fireEvent.click(within(files).getByRole('button', { name: 'img/a.png' }))
    expect(
      within(screen.getByTestId('review-ask-file')).getByRole('img'),
    ).toHaveAttribute(
      'src',
      expect.stringContaining('/asks/Q1/files/raw?path=img%2Fa.png'),
    )
    const changes = within(card('Q1')).getByRole('button', {
      name: 'Request changes',
    })
    // Changes need a note
    expect(changes).toBeDisabled()
    fireEvent.change(
      within(card('Q1')).getByRole('textbox', { name: 'Your note on Q1' }),
      { target: { value: 'split it' } },
    )
    api.answerAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'answered', choice: 2 }),
      queued: false,
      recorded: true,
      delivered: true,
    })
    await act(async () => {
      fireEvent.click(changes)
    })
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      choice: 2,
      text: 'split it',
      updated: 'Q1-1',
    })
  })

  it('says only a signed-in browser answers a review, its files still readable', async () => {
    api.fetchAskFile.mockResolvedValue({ kind: 'text', text: 'body', size: 4 })
    await show([ask('Q1', { kind: 'review', files: ['a.txt'] }), ask('Q2')], {
      canReview: false,
    })
    expect(card('Q1')).toHaveTextContent(
      'Only a browser signed in to Termote answers a review',
    )
    expect(
      within(card('Q1')).queryByRole('button', { name: 'Approve' }),
    ).toBeNull()
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'a.txt' }))
    })
    expect(screen.getByTestId('review-ask-file')).toHaveTextContent('body')
    // Nor dismisses it; an ordinary question stays dismissible
    expect(
      within(card('Q1')).queryByRole('button', { name: 'Dismiss Q1' }),
    ).toBeNull()
    expect(
      within(card('Q2')).getByRole('button', { name: 'Dismiss Q2' }),
    ).toBeEnabled()
  })

  it("opens a machine's review files here", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    api.fetchAskFile.mockResolvedValue({ kind: 'text', text: 'x', size: 1 })
    try {
      await show([ask('Q1', { kind: 'review', files: ['a.md'] })])
      await act(async () => {
        fireEvent.click(
          within(card('Q1')).getByRole('button', { name: 'a.md' }),
        )
      })
      expect(api.fetchAskFile).toHaveBeenCalledWith('Q1', 'a.md')
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it('tells a refused review file in its viewer', async () => {
    api.fetchAskFile.mockRejectedValue(
      new RequestError(400, 'review_file_invalid', 'x'),
    )
    await show([ask('Q1', { kind: 'review', files: ['a.md'] })])
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'a.md' }))
    })
    expect(
      within(screen.getByTestId('review-ask-file')).getByRole('alert'),
    ).toHaveTextContent('That file cannot be reviewed')
    api.answerAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'answered', choice: 1 }),
      queued: false,
      recorded: true,
    })
    await act(async () => {
      fireEvent.click(
        within(card('Q1')).getByRole('button', { name: 'Approve' }),
      )
    })
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      choice: 1,
      text: '',
      updated: 'Q1-1',
    })
  })

  it('names the review files that changed since the ask and reads the open one again', async () => {
    api.fetchAskFile.mockResolvedValue({ kind: 'text', text: 'v1', size: 2 })
    await show([ask('Q1', { kind: 'review', files: ['a.txt', 'b.txt'] })])
    await act(async () => {
      fireEvent.click(within(card('Q1')).getByRole('button', { name: 'a.txt' }))
    })
    expect(screen.getByTestId('review-ask-file')).toHaveTextContent('v1')
    api.fetchAskFile.mockResolvedValue({ kind: 'text', text: 'v2', size: 2 })
    api.answerAsk.mockRejectedValue(
      new RequestError(409, 'review_files_changed', 'x', {
        files: ['a.txt', 'b.txt'],
      }),
    )
    await act(async () => {
      fireEvent.click(
        within(card('Q1')).getByRole('button', { name: 'Approve' }),
      )
    })
    expect(card('Q1')).toHaveTextContent(
      'These files changed since the agent asked: a.txt, b.txt',
    )
    expect(api.fetchAskFile).toHaveBeenCalledTimes(2)
    expect(screen.getByTestId('review-ask-file')).toHaveTextContent('v2')
    // Still open, and answerable again
    expect(
      within(card('Q1')).getByRole('button', { name: 'Approve' }),
    ).toBeEnabled()
    // A refusal without the list still says so
    api.answerAsk.mockRejectedValue(
      new RequestError(409, 'review_files_changed', 'x'),
    )
    await act(async () => {
      fireEvent.click(
        within(card('Q1')).getByRole('button', { name: 'Approve' }),
      )
    })
    expect(card('Q1')).toHaveTextContent(
      'Files of this review changed since the agent asked: read them again',
    )
  })

  it('dismisses an ask after a confirmation on its card', async () => {
    await show([ask('Q1'), ask('Q2')])
    let done = (_v: unknown) => {}
    api.dismissAsk.mockReturnValue(new Promise((ok) => (done = ok)))
    const open = within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' })
    fireEvent.click(open)
    expect(api.dismissAsk).not.toHaveBeenCalled()
    const group = within(card('Q1')).getByRole('group', { name: 'Dismiss Q1' })
    expect(group).toHaveTextContent(
      'Dismiss Q1? The agent that asked is told you chose not to answer it.',
    )
    // Confirming: the answer is held, the focus in the confirmation
    expect(within(group).getByRole('button', { name: 'Cancel' })).toHaveFocus()
    expect(
      within(card('Q1')).getByRole('button', { name: 'Yes' }),
    ).toBeDisabled()
    expect(within(card('Q1')).getByRole('textbox')).toBeDisabled()
    fireEvent.submit(within(card('Q1')).getByRole('textbox').closest('form')!)
    expect(api.answerAsk).not.toHaveBeenCalled()
    fireEvent.click(within(group).getByRole('button', { name: 'Dismiss' }))
    expect(api.dismissAsk).toHaveBeenCalledWith('Q1', 'Q1-1')
    for (const b of within(card('Q1')).getAllByRole('button'))
      expect(b).toBeDisabled()
    // Escape does nothing while it is sent
    fireEvent.keyDown(group, { key: 'Escape' })
    expect(group).toBeInTheDocument()
    await act(async () => {
      done({ ask: ask('Q1', { state: 'dismissed', answeredBy: 'pwa' }) })
    })
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    expect(card('Q2')).toBeVisible()
    expect(within(region()).getByRole('status')).toHaveTextContent(
      'Q1 dismissed',
    )
  })

  it('cancels a dismissal with its button or Escape, the focus back on Dismiss', async () => {
    await show([ask('Q1')])
    const open = within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' })
    fireEvent.click(open)
    fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Cancel' }))
    expect(
      within(card('Q1')).queryByRole('group', { name: 'Dismiss Q1' }),
    ).toBeNull()
    expect(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    ).toHaveFocus()
    expect(
      within(card('Q1')).getByRole('button', { name: 'Yes' }),
    ).toBeEnabled()

    fireEvent.click(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    )
    const group = within(card('Q1')).getByRole('group', { name: 'Dismiss Q1' })
    // Another key does nothing
    fireEvent.keyDown(group, { key: 'Enter' })
    expect(
      within(card('Q1')).getByRole('group', { name: 'Dismiss Q1' }),
    ).toBeInTheDocument()
    fireEvent.keyDown(group, { key: 'Escape' })
    expect(
      within(card('Q1')).queryByRole('group', { name: 'Dismiss Q1' }),
    ).toBeNull()
    expect(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    ).toHaveFocus()
    expect(api.dismissAsk).not.toHaveBeenCalled()
  })

  it('tells a refused dismissal on the card, which stays', async () => {
    await show([ask('Q1')])
    api.dismissAsk.mockRejectedValue(refusal('ask_busy'))
    fireEvent.click(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    )
    await act(async () => {
      fireEvent.click(
        within(card('Q1')).getByRole('button', { name: 'Dismiss' }),
      )
    })
    expect(within(card('Q1')).getByRole('alert')).toHaveTextContent(
      'An answer to this question is being sent. Try again',
    )
    expect(
      within(card('Q1')).getByRole('button', { name: 'Dismiss' }),
    ).toBeEnabled()
    // Not a refusal: a sentence of its own
    api.dismissAsk.mockRejectedValue(new Error('offline'))
    await act(async () => {
      fireEvent.click(
        within(card('Q1')).getByRole('button', { name: 'Dismiss' }),
      )
    })
    expect(within(card('Q1')).getByRole('alert')).toHaveTextContent(
      'Could not dismiss the question',
    )
    // Opening it again clears the sentence
    fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Cancel' }))
    fireEvent.click(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    )
    expect(within(card('Q1')).queryByRole('alert')).toBeNull()
  })

  it('reads the asks again after one was dismissed or answered elsewhere', async () => {
    await show([ask('Q1')])
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1', { state: 'answered', answeredBy: 'agent' })],
      readOnly: false,
    })
    api.dismissAsk.mockRejectedValue(refusal('ask_closed'))
    fireEvent.click(
      within(card('Q1')).getByRole('button', { name: 'Dismiss Q1' }),
    )
    await act(async () => {
      fireEvent.click(
        within(card('Q1')).getByRole('button', { name: 'Dismiss' }),
      )
    })
    expect(api.fetchAsks).toHaveBeenCalledTimes(2)
    expect(screen.queryByRole('region', { name: 'Waiting on you' })).toBeNull()
  })

  it('tells a view-only device only how many wait, and their ids', async () => {
    await show(
      [
        { id: 'Q1', state: 'open', created: '2026-11-24T09:55:00Z' },
        { id: 'Q4', state: 'open', created: '2026-11-24T09:56:00Z', job: 'j1' },
      ],
      { listReadOnly: true },
    )
    expect(
      within(region()).getByText(
        '2 questions wait on a device with full access',
      ),
    ).toBeVisible()
    expect(
      within(region())
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['Q1', 'Q4'])
    expect(within(region()).queryByRole('button')).toBeNull()
    expect(within(region()).queryByRole('textbox')).toBeNull()
    expect(screen.queryByRole('article')).toBeNull()
  })

  it('shows no content on a view-only device, whatever the list holds', async () => {
    await show([ask('Q1')], { readOnly: true })
    expect(
      within(region()).getByText(
        '1 question waits on a device with full access',
      ),
    ).toBeVisible()
    expect(screen.queryByText('question Q1')).toBeNull()
    expect(within(region()).queryByRole('button')).toBeNull()
    expect(screen.queryByText('Dismiss')).toBeNull()
  })

  it('shows nothing on a server without asks (404), nor with none open', async () => {
    api.fetchAsks.mockRejectedValue(new RequestError(404, '', 'not found'))
    render(<Harness />)
    await act(() => reloadJobs())
    expect(screen.queryByRole('region')).toBeNull()

    resetJobs()
    await show([ask('Q1', { state: 'answered' })])
    expect(screen.queryByRole('region', { name: 'Waiting on you' })).toBeNull()
  })

  it('sends no empty answer, nor a second one while one is sent', async () => {
    await show([ask('Q1', { text: undefined, choices: undefined })])
    const box = within(card('Q1')).getByRole('textbox')
    const form = box.closest('form')!
    // No text: the ask is shown with an empty body, and only a text answer
    // (besides Dismiss)
    expect(within(card('Q1')).getAllByRole('button')).toHaveLength(2)
    fireEvent.change(box, { target: { value: '  \n ' } })
    fireEvent.submit(form)
    expect(api.answerAsk).not.toHaveBeenCalled()
    let done = (_v: unknown) => {}
    api.answerAsk.mockReturnValue(new Promise((ok) => (done = ok)))
    fireEvent.change(box, { target: { value: 'go' } })
    fireEvent.submit(form)
    fireEvent.submit(form)
    expect(api.answerAsk).toHaveBeenCalledTimes(1)
    await act(async () => {
      done({
        ask: ask('Q1', { state: 'answered' }),
        queued: false,
        recorded: true,
      })
    })
  })

  it('drops the note that an answer went out after a while', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    try {
      await show([ask('Q1')])
      api.answerAsk.mockResolvedValue({
        ask: ask('Q1', { state: 'answered' }),
        queued: false,
        recorded: true,
      })
      await act(async () => {
        fireEvent.click(within(card('Q1')).getByRole('button', { name: 'Yes' }))
      })
      expect(within(region()).getByRole('status')).toHaveTextContent('Sent')
      act(() => vi.advanceTimersByTime(8000))
      expect(
        screen.queryByRole('region', { name: 'Waiting on you' }),
      ).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('keeps the note of a second answer for its whole while', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    try {
      await show([ask('Q1'), ask('Q2')])
      for (const id of ['Q1', 'Q2']) {
        api.answerAsk.mockResolvedValueOnce({
          ask: ask(id, { state: 'answered' }),
          queued: false,
          recorded: true,
        })
        await act(async () => {
          fireEvent.click(within(card(id)).getByRole('button', { name: 'Yes' }))
        })
        act(() => vi.advanceTimersByTime(7000))
      }
      // The second "Sent" started its own 8 s
      expect(within(region()).getByRole('status')).toHaveTextContent('Sent')
      act(() => vi.advanceTimersByTime(1000))
      expect(
        screen.queryByRole('region', { name: 'Waiting on you' }),
      ).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })
})
