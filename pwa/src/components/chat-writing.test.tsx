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
    expect(container).toBeEmptyDOMElement()
  })

  it('shows nothing while a dialog is open', () => {
    store.activity = { label: 'Working', writing: 'Looking at it' }
    store.dialog = true
    const { container } = show()
    expect(container).toBeEmptyDOMElement()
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
