import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetChatRunningOpen } from '../hooks/use-chat-running'
import type { Subagents } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import {
  addOutgoing,
  resetOutgoing,
  settleOutgoing,
} from '../utils/chat-outgoing'
import { ChatRunningCard, ChatRunningChip } from './chat-running'

const activity = vi.hoisted(() => ({
  value: {} as {
    activity: { background?: string } | undefined
    dialog: boolean
  },
  panes: [] as (string | undefined)[],
}))
vi.mock('../hooks/use-agent-prompt', () => ({
  useAgentActivity: (pane: string | undefined) => {
    activity.panes.push(pane)
    return activity.value
  },
}))
const subagents = vi.hoisted(() => ({
  tree: undefined as Subagents | undefined,
  open: [] as boolean[],
}))
vi.mock('../hooks/use-subagents', () => ({
  useSubagents: (_pane: string, open: boolean) => {
    subagents.open.push(open)
    return { tree: subagents.tree, error: false }
  },
}))

const where = { paneId: '%1', agentName: 'claude', status: 'idle' as const }
const running = (id: string, description?: string) => ({
  id,
  type: 'code-reviewer',
  description,
  status: 'running' as const,
  depth: 1,
  children: [],
})

beforeEach(() => {
  resetChatRunningOpen()
  resetOutgoing()
  activity.value = { activity: undefined, dialog: false }
  activity.panes = []
  subagents.tree = undefined
  subagents.open = []
})

const both = () => (
  <>
    <ChatRunningChip {...where} />
    <ChatRunningCard {...where} />
  </>
)

describe('ChatRunningChip', () => {
  it('is not drawn while nothing runs, and reads no tree for another agent', () => {
    const { container, rerender } = render(both())
    expect(container).toBeEmptyDOMElement()
    rerender(<ChatRunningChip {...where} agentName="codex" />)
    expect(container).toBeEmptyDOMElement()
    expect(subagents.open.at(-1)).toBe(false)
    // An agent Chat has no input for: its terminal line is not read
    activity.panes = []
    rerender(<ChatRunningChip {...where} agentName={undefined} />)
    expect(activity.panes).toEqual([undefined])
  })

  it('says what the terminal counts and how many subagents run, in one chip', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    subagents.tree = {
      nodes: [
        running('a1'),
        running('a2'),
        { ...running('a3'), status: 'done' },
      ],
    }
    render(both())
    const chip = screen.getByTestId('chat-running-chip')
    expect(chip).toHaveTextContent('1 shell · 2 subagents')
    expect(screen.getByRole('status')).toHaveTextContent(
      'Running: 1 shell · 2 subagents',
    )
    expect(chip).toHaveAttribute('aria-expanded', 'false')
    expect(chip).toHaveAttribute('aria-controls', 'chat-running-card')
    fireEvent.click(chip)
    expect(chip).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('region', { name: 'Running' })).toHaveAttribute(
      'id',
      'chat-running-card',
    )
    fireEvent.click(chip)
    expect(screen.queryByRole('region', { name: 'Running' })).toBeNull()
  })

  it('counts only subagents for an OpenCode session, no background read', () => {
    subagents.tree = { nodes: [running('a1')] }
    render(<ChatRunningChip {...where} agentName="opencode" />)
    expect(screen.getByTestId('chat-running-chip')).toHaveTextContent(
      '1 subagent',
    )
  })

  it('leaves out the background while a dialog asks or a message just sent waits', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: true }
    const { container, rerender } = render(both())
    expect(container).toBeEmptyDOMElement()
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    rerender(both())
    expect(screen.getByTestId('chat-running-chip')).toBeInTheDocument()
    act(() => {
      settleOutgoing(addOutgoing('%1', 'go on', 'e0'), 'sent')
    })
    expect(container).toBeEmptyDOMElement()
  })
})

describe('ChatRunningCard', () => {
  it('names each command, newest first, with its kind and how long it has run', () => {
    activity.value = { activity: { background: '3 shells' }, dialog: false }
    subagents.tree = {
      nodes: [],
      commands: [
        { id: 'b1', title: '', kind: 'shell' },
        {
          id: 'b2',
          title: 'Wait for CI',
          kind: 'monitor',
          startTs: new Date(Date.now() - 5_000).toISOString(),
        },
        { id: 'b3', title: 'review', kind: 'workflow', startTs: 'not a time' },
      ],
    }
    render(both())
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    const rows = screen.getAllByRole('listitem')
    expect(rows.map((r) => r.textContent)).toEqual([
      'reviewworkflow',
      'Wait for CImonitor · 5s',
      'Background commandshell',
    ])
    expect(screen.getByText('3 shells running')).toBeInTheDocument()
    // Its own button closes it
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('region', { name: 'Running' })).toBeNull()
  })

  it('says the count alone before the server has listed a command', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    render(both())
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    expect(screen.getByText('1 shell running')).toBeInTheDocument()
    expect(screen.queryAllByRole('listitem')).toHaveLength(0)
    // Another key than Esc leaves it open
    fireEvent.keyDown(screen.getByRole('region', { name: 'Running' }), {
      key: 'Enter',
    })
    expect(screen.getByRole('region', { name: 'Running' })).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('region', { name: 'Running' }), {
      key: 'Escape',
    })
    expect(screen.queryByRole('region', { name: 'Running' })).toBeNull()
  })

  it('closes by itself once nothing runs', () => {
    subagents.tree = { nodes: [running('a1', 'Trace the lexer')] }
    const { rerender } = render(both())
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    expect(screen.getByText('1 subagent running')).toBeInTheDocument()
    expect(screen.getByText('Trace the lexer')).toBeInTheDocument()
    subagents.tree = { nodes: [] }
    rerender(both())
    expect(screen.queryByRole('region', { name: 'Running' })).toBeNull()
    // Something runs again: it stays closed until asked
    subagents.tree = { nodes: [running('a2')] }
    rerender(both())
    expect(screen.queryByRole('region', { name: 'Running' })).toBeNull()
  })

  it('reads in Vietnamese', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    subagents.tree = {
      nodes: [running('a1')],
      // A kind a newer server may send reads as a shell
      commands: [{ id: 'b1', title: '', kind: 'later' as never }],
    }
    renderWithLocale(both(), 'vi')
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    expect(screen.getByTestId('chat-running-chip')).toHaveTextContent(
      '1 shell · 1 subagent',
    )
    expect(screen.getByRole('region', { name: 'Đang chạy' })).toHaveTextContent(
      'Lệnh chạy nềnshell',
    )
  })

  it('has no pane: nothing', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    const { container } = render(
      <>
        <ChatRunningChip {...where} paneId={undefined} />
        <ChatRunningCard {...where} paneId={undefined} />
      </>,
    )
    // The chip shows, but has no card to open
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    expect(container.querySelector('[data-chat-running]')).toBeNull()
    expect(activity.panes).toContain(undefined)
  })
})
