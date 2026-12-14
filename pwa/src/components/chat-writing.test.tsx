import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AgentActivity, TranscriptEntry } from '../hooks/use-mux-api'
import { ChatWriting } from './chat-writing'

const store: { activity: AgentActivity | null; dialog: boolean } = {
  activity: null,
  dialog: false,
}
vi.mock('../hooks/use-agent-prompt', () => ({
  useAgentActivity: () => ({
    activity: store.activity,
    dialog: store.dialog,
    queued: [],
  }),
}))

const show = (entries: TranscriptEntry[] = []) =>
  render(
    <ChatWriting
      paneId="p"
      status="working"
      agent="Claude Code"
      entries={entries}
    />,
  )

describe('ChatWriting', () => {
  beforeEach(() => {
    store.activity = null
    store.dialog = false
  })

  it('shows nothing without a reply being written', () => {
    store.activity = { label: 'Working' }
    const { container } = show()
    expect(container.querySelector('[data-chat-writing]')).toBeNull()
    expect(container.querySelector('[aria-live]')).toBeEmptyDOMElement()
  })

  it('shows nothing while a dialog is open', () => {
    store.activity = { label: 'Working', writing: 'Looking at it' }
    store.dialog = true
    const { container } = show()
    expect(container.querySelector('[data-chat-writing]')).toBeNull()
  })

  it('keeps one polite live region while the reply comes and goes', () => {
    store.activity = { label: 'Working' }
    const { container, rerender } = show()
    const live = container.querySelector('[aria-live="polite"]')
    expect(live).toHaveClass('my-0')
    store.activity = { label: 'Working', writing: 'Looking at it' }
    rerender(
      <ChatWriting
        paneId="p"
        status="working"
        agent="Claude Code"
        entries={[]}
      />,
    )
    expect(container.querySelector('[aria-live="polite"]')).toBe(live)
    expect(live).not.toHaveClass('my-0')
    expect(live?.querySelector('[data-chat-writing]')).toHaveTextContent(
      'Looking at it',
    )
  })

  it('keeps a reply that only opens like an earlier one', () => {
    const opening =
      'I will inspect the failing tests and the helper functions before changing anything.'
    store.activity = { label: 'Working', writing: `${opening}\nThen the docs.` }
    show([
      { id: 'u1', role: 'user', parts: [{ kind: 'text', text: 'one' }] },
      {
        id: 'a1',
        role: 'assistant',
        parts: [{ kind: 'text', text: `${opening} Then the API.` }],
      },
      { id: 'u2', role: 'user', parts: [{ kind: 'text', text: 'two' }] },
      {
        id: 'a2',
        role: 'assistant',
        parts: [{ kind: 'text', text: `${opening} Then the CLI.` }],
      },
    ])
    expect(screen.getByText(/Then the docs\./)).toBeInTheDocument()
  })

  it('shows the reply, its rows joined, until a recent reply holds it', () => {
    store.activity = { label: 'Working', writing: 'Looking at\nit now' }
    const older: TranscriptEntry[] = [
      {
        id: 'u',
        role: 'user',
        parts: [{ kind: 'text', text: 'Looking at it now' }],
      },
      {
        id: 'a',
        role: 'assistant',
        parts: [
          { kind: 'tool', toolId: 't', tool: 'Bash' },
          { kind: 'text' },
          { kind: 'text', text: 'Something else' },
        ],
      },
    ]
    const { rerender } = show(older)
    expect(screen.getByText('✦ Claude Code is writing…')).toBeInTheDocument()
    expect(screen.getByText('Looking at it now')).toBeInTheDocument()
    rerender(
      <ChatWriting
        paneId="p"
        status="working"
        agent="Claude Code"
        entries={[
          ...older,
          {
            id: 'b',
            role: 'assistant',
            parts: [{ kind: 'text', text: 'Looking at **it** now.' }],
          },
        ]}
      />,
    )
    expect(screen.queryByText('✦ Claude Code is writing…')).toBeNull()
  })

  describe('a block the transcript holds in other words', () => {
    const turn = (...texts: string[]): TranscriptEntry[] => [
      { id: 'u', role: 'user', parts: [{ kind: 'text', text: 'go' }] },
      ...texts.map(
        (text, i): TranscriptEntry => ({
          id: `a${i}`,
          role: 'assistant',
          parts: [{ kind: 'text', text }],
        }),
      ),
    ]
    const block =
      'I will inspect the failing tests and the helpers first, then fix it.'
    const at = (entries: TranscriptEntry[]) => (
      <ChatWriting
        paneId="p"
        status="working"
        agent="Claude Code"
        entries={entries}
      />
    )

    it('goes when a text opening as it does comes in, the next block shows', () => {
      store.activity = { label: 'Working', writing: block }
      const { rerender } = render(at(turn()))
      expect(screen.getByText(block)).toBeInTheDocument()
      // The transcript's words differ past the opening: inTranscript misses it
      rerender(
        at(
          turn(
            'I will inspect the failing tests and the helpers first; the fix follows.',
          ),
        ),
      )
      expect(screen.queryByText('✦ Claude Code is writing…')).toBeNull()
      store.activity = { label: 'Working', writing: 'Now the docs.' }
      rerender(
        at(
          turn(
            'I will inspect the failing tests and the helpers first; the fix follows.',
          ),
        ),
      )
      expect(screen.getByText('Now the docs.')).toBeInTheDocument()
    })

    it('comes back as a block still being written grows', () => {
      store.activity = { label: 'Working', writing: block }
      const { rerender } = render(at(turn()))
      // An earlier block reaching the transcript late, opening alike
      rerender(
        at(
          turn(
            'I will inspect the failing tests and the helpers first. Done before.',
          ),
        ),
      )
      expect(screen.queryByText(block)).toBeNull()
      store.activity = { label: 'Working', writing: `${block}\nMore` }
      rerender(
        at(
          turn(
            'I will inspect the failing tests and the helpers first. Done before.',
          ),
        ),
      )
      expect(screen.getByText(`${block} More`)).toBeInTheDocument()
    })

    it('goes when the block comes in after an earlier one of its entry', () => {
      const intro = 'First I list the plan for the change.'
      const entry = (...texts: string[]): TranscriptEntry[] => [
        { id: 'u', role: 'user', parts: [{ kind: 'text', text: 'go' }] },
        {
          id: 'a',
          role: 'assistant',
          parts: texts.map((text) => ({ kind: 'text' as const, text })),
        },
      ]
      store.activity = { label: 'Working', writing: block }
      const { rerender } = render(at(entry(intro)))
      expect(screen.getByText(block)).toBeInTheDocument()
      rerender(
        at(
          entry(
            intro,
            'I will inspect the failing tests and the helpers first; the fix follows.',
          ),
        ),
      )
      expect(screen.queryByText(block)).toBeNull()
    })

    it('stays for a new text that opens otherwise, or with no block shown', () => {
      store.activity = { label: 'Working' }
      const { rerender } = render(at(turn()))
      store.activity = { label: 'Working', writing: block }
      rerender(at(turn('Something else entirely.')))
      expect(screen.getByText(block)).toBeInTheDocument()
    })
  })
})
