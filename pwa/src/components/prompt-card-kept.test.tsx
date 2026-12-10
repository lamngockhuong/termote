import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AgentPrompt } from '../hooks/use-mux-api'
import { remapPanes } from '../utils/pane-remap'
import { PromptCard } from './prompt-card'
import { forgetDraft } from './prompt-draft'

// A card leaves the page with the composer whenever the pane shows its
// terminal: what was chosen on it comes back with it.

const mockAnswer = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  answerAgentPrompt: (...a: unknown[]) => mockAnswer(...a),
}))
vi.mock('../hooks/use-haptic', () => ({
  useHaptic: () => ({ trigger: vi.fn(), isSupported: true }),
}))

const questions: AgentPrompt = {
  promptId: 'q1',
  kind: 'form',
  hook: true,
  title: 'Size, Extras',
  fields: [
    {
      key: 'q0',
      type: 'string',
      title: 'Size',
      required: true,
      notes: true,
      custom: true,
      options: [
        { value: 'Small', label: 'Small' },
        { value: 'Large', label: 'Large' },
      ],
    },
    {
      key: 'q1',
      type: 'multiselect',
      title: 'Extras',
      custom: true,
      options: [
        { value: 'Milk', label: 'Milk' },
        { value: 'Sugar', label: 'Sugar' },
      ],
    },
  ],
}

const single: AgentPrompt = {
  promptId: 's1',
  kind: 'select',
  title: 'Which color?',
  options: [
    { index: 1, label: 'Red' },
    { index: 2, label: 'Blue' },
  ],
  freeText: { index: 3, label: 'Type something' },
}

function card(prompt: AgentPrompt, paneId = '%3') {
  return (
    <PromptCard
      paneId={paneId}
      agentName="claude"
      prompt={prompt}
      showView={vi.fn()}
      onAnswered={vi.fn()}
      onChanged={vi.fn()}
    />
  )
}

const tab = (name: string) => screen.getByRole('tab', { name: RegExp(name) })

beforeEach(() => {
  vi.clearAllMocks()
  mockAnswer.mockResolvedValue(undefined)
})

describe('PromptCard shown again', () => {
  it('comes back on the tab it was left on, with its answers, text and note', () => {
    const first = render(card(questions))
    fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
    fireEvent.change(screen.getByLabelText('Note for Size'), {
      target: { value: 'for two' },
    })
    fireEvent.click(screen.getByRole('radio', { name: 'Large' }))
    // Picked: on to Extras, where one is ticked and other text is typed
    fireEvent.click(screen.getByRole('checkbox', { name: 'Sugar' }))
    fireEvent.click(screen.getByRole('button', { name: 'Other…' }))
    fireEvent.change(screen.getByLabelText('Other answer'), {
      target: { value: 'Cinnamon' },
    })
    first.unmount()

    render(card({ ...questions }))
    expect(tab('Extras')).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('checkbox', { name: 'Sugar' })).toBeChecked()
    expect(screen.getByRole('checkbox', { name: 'Milk' })).not.toBeChecked()
    expect(screen.getByLabelText('Other answer')).toHaveValue('Cinnamon')
    fireEvent.click(tab('Size'))
    expect(screen.getByRole('radio', { name: 'Large' })).toBeChecked()
    expect(screen.getByLabelText('Note for Size')).toHaveValue('for two')
  })

  it('keeps the text typed for a single question', () => {
    const first = render(card(single))
    fireEvent.click(screen.getByRole('button', { name: /3\.\s*Other/ }))
    fireEvent.change(screen.getByRole('textbox'), {
      target: { value: 'Green' },
    })
    first.unmount()
    render(card(single))
    expect(screen.getByRole('textbox')).toHaveValue('Green')
  })

  it('keeps the text when the server gave the same question a new id', () => {
    const first = render(card(single))
    fireEvent.click(screen.getByRole('button', { name: /3\.\s*Other/ }))
    fireEvent.change(screen.getByRole('textbox'), {
      target: { value: 'Green' },
    })
    first.unmount()
    render(card({ ...single, promptId: 's2' }))
    expect(screen.getByRole('textbox')).toHaveValue('Green')
  })

  it('starts afresh for another question, or the same one on another pane', () => {
    const first = render(card(questions))
    fireEvent.click(screen.getByRole('radio', { name: 'Large' }))
    first.unmount()

    const other = render(card(questions, '%4'))
    expect(tab('Size')).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('radio', { name: 'Large' })).not.toBeChecked()
    other.unmount()

    const changed: AgentPrompt = {
      ...questions,
      fields: questions.fields?.map((f) =>
        f.key === 'q0' ? { ...f, title: 'Cup' } : f,
      ),
    }
    const next = render(card(changed))
    expect(screen.getByRole('radio', { name: 'Large' })).not.toBeChecked()
    next.unmount()
    // That question replaced the first one's draft on the pane
    render(card(questions))
    expect(screen.getByRole('radio', { name: 'Large' })).not.toBeChecked()
  })

  it('starts afresh once the answer was sent, or the draft forgotten', async () => {
    const first = render(card(single))
    fireEvent.click(screen.getByRole('button', { name: /3\.\s*Other/ }))
    fireEvent.change(screen.getByRole('textbox'), {
      target: { value: 'Green' },
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    })
    expect(mockAnswer).toHaveBeenCalledWith('%3', 's1', { text: 'Green' })
    first.unmount()
    const again = render(card(single))
    expect(screen.queryByRole('textbox')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: /3\.\s*Other/ }))
    again.unmount()
    forgetDraft('%3')
    render(card(single))
    expect(screen.queryByRole('textbox')).toBeNull()
  })
})

describe('PromptCard folded', () => {
  const fold = () =>
    fireEvent.click(screen.getByRole('button', { name: 'Fold the question' }))
  const unfold = () =>
    fireEvent.click(screen.getByRole('button', { name: 'Show the question' }))

  it('folds to one line naming the question shown, and opens as it was', () => {
    render(card(questions))
    fireEvent.click(screen.getByRole('radio', { name: 'Large' }))
    fold()
    expect(
      screen.getByRole('button', { name: 'Show the question' }),
    ).toHaveAttribute('aria-expanded', 'false')
    // The tab shown is named; its answers and the actions are kept, hidden
    expect(screen.getByText('Extras', { selector: 'p.truncate' })).toBeVisible()
    expect(screen.queryByRole('tab')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
    unfold()
    expect(tab('Extras')).toHaveAttribute('aria-selected', 'true')
    fireEvent.click(tab('Size'))
    expect(screen.getByRole('radio', { name: 'Large' })).toBeChecked()
    // On the send tab, folded: that the answers are reviewed
    fireEvent.click(tab('Submit'))
    fold()
    expect(
      screen.getByText('Review your answers', { selector: 'p.truncate' }),
    ).toBeVisible()
  })

  it('a single question folds to its title, and stays folded shown again', () => {
    const first = render(card(single))
    fold()
    expect(screen.getAllByText('Which color?')[0]).toBeVisible()
    expect(screen.queryByRole('button', { name: /1\.\s*Red/ })).toBeNull()
    first.unmount()
    render(card(single))
    expect(
      screen.getByRole('button', { name: 'Show the question' }),
    ).toBeInTheDocument()
    unfold()
    expect(screen.getByRole('button', { name: /1\.\s*Red/ })).toBeVisible()
  })

  it('the overview queue and view-only cards do not fold', () => {
    const { unmount } = render(
      <PromptCard
        paneId="%3"
        prompt={single}
        showView={vi.fn()}
        onAnswered={vi.fn()}
        onChanged={vi.fn()}
        layout="wide"
      />,
    )
    expect(
      screen.queryByRole('button', { name: 'Fold the question' }),
    ).toBeNull()
    unmount()
    render(
      <PromptCard
        paneId="%3"
        prompt={single}
        readOnly
        showView={vi.fn()}
        onAnswered={vi.fn()}
        onChanged={vi.fn()}
      />,
    )
    expect(screen.queryByRole('button')).toBeNull()
  })
})

describe('drafts and shifted pane ids', () => {
  it('a pane id that names another pane now has no draft', () => {
    const first = render(card(single))
    fireEvent.click(screen.getByRole('button', { name: /3\.\s*Other/ }))
    first.unmount()
    remapPanes({ moved: new Map(), stale: new Set(['%3']) })
    render(card(single))
    expect(screen.queryByRole('textbox')).toBeNull()
  })
})
