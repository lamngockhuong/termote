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
})
