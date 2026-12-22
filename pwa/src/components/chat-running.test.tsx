import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  CHAT_ENDED_MAX,
  chatEnded,
  resetChatRunningOpen,
} from '../hooks/use-chat-running'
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
    // Its dot glows in steps with the other moving icons (IconMotion)
    expect(chip.querySelector('[data-motion="pulse"] > span')).not.toBeNull()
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

  it('closes on a tap outside it, not on one inside it or on the chip', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    render(
      <>
        {both()}
        <textarea aria-label="Message" />
      </>,
    )
    const chip = screen.getByTestId('chat-running-chip')
    fireEvent.click(chip)
    const card = () => screen.queryByRole('region', { name: 'Running' })
    fireEvent.pointerDown(screen.getByText('1 shell running'))
    expect(card()).toBeInTheDocument()
    // The chip's own click closes it, once
    fireEvent.pointerDown(chip)
    expect(card()).toBeInTheDocument()
    fireEvent.click(chip)
    expect(card()).toBeNull()
    fireEvent.click(chip)
    fireEvent.pointerDown(screen.getByRole('textbox', { name: 'Message' }))
    expect(card()).toBeNull()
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

describe('what ended', () => {
  const at = (m: number, s = 0) =>
    `2026-12-13T01:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}.000Z`
  const review = {
    id: 'a9',
    type: 'code-reviewer',
    description: 'Review memory and jobs diff',
    status: 'done' as const,
    startTs: at(0),
    endTs: at(3, 15),
    tokens: 106_000,
    depth: 1,
    children: [],
  }
  const build = {
    id: 'b1',
    title: 'Run the dev desktop build',
    kind: 'shell' as const,
    startTs: at(0),
    status: 'done' as const,
    endTs: at(5, 25),
  }

  it('leaves the chip dimmed, "2 ended", and the card says nothing runs', () => {
    subagents.tree = { nodes: [review], ended: [build] }
    render(both())
    const chip = screen.getByTestId('chat-running-chip')
    expect(chip).toHaveTextContent('2 ended')
    expect(chip).not.toHaveAttribute('data-running')
    expect(chip).toHaveAttribute('title', 'Show what ended recently')
    // Nothing is announced as running
    expect(screen.queryByRole('status')).toBeNull()
    fireEvent.click(chip)
    const card = screen.getByRole('region', { name: 'Running' })
    expect(card).toHaveTextContent('Nothing running right now')
    // Unfolded while nothing runs, the last to end first
    const fold = screen.getByRole('button', { name: '2 recently ended' })
    expect(fold).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getAllByRole('listitem').map((r) => r.textContent)).toEqual([
      'Run the dev desktop buildshell · 5m 25s',
      'Review memory and jobs diffcode-reviewer · 3m 15s · ↓ 106k tokens',
    ])
    expect(screen.getAllByRole('img', { name: 'done' })).toHaveLength(2)
    fireEvent.click(fold)
    expect(fold).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryAllByRole('listitem')).toHaveLength(0)
  })

  it('names a command the server sent no title for (a view-only device)', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    subagents.tree = {
      nodes: [],
      commands: [{ id: 'b9', title: '', kind: 'shell' }],
      ended: [{ ...build, title: '' }],
    }
    render(both())
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    fireEvent.click(screen.getByRole('button', { name: '1 recently ended' }))
    expect(screen.getAllByRole('listitem').map((r) => r.textContent)).toEqual([
      'Background commandshell',
      'Background commandshell · 5m 25s',
    ])
  })

  it('is folded while something runs; an ended subagent opens its conversation', () => {
    const onOpen = vi.fn()
    subagents.tree = {
      nodes: [running('a1'), { ...review, status: 'error' }],
      ended: [
        { ...build, id: 'b2', title: '', status: 'stopped', endTs: undefined },
        // No start read, a kind a newer server may send: a shell's word
        {
          ...build,
          id: 'b3',
          title: 'Later',
          kind: 'later' as never,
          startTs: undefined,
        },
      ],
    }
    render(
      <>
        <ChatRunningChip {...where} />
        <ChatRunningCard {...where} onOpen={onOpen} />
      </>,
    )
    const chip = screen.getByTestId('chat-running-chip')
    expect(chip).toHaveTextContent('1 subagent')
    expect(chip).toHaveAttribute('data-running')
    fireEvent.click(chip)
    expect(screen.queryByText('Nothing running right now')).toBeNull()
    const fold = screen.getByRole('button', { name: '3 recently ended' })
    expect(fold).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(fold)
    // The failed subagent, then the stopped command with no end time
    expect(screen.getByRole('img', { name: 'failed' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'stopped' })).toBeInTheDocument()
    expect(screen.getByText('Background command')).toBeInTheDocument()
    expect(screen.getAllByText('shell')).toHaveLength(2)
    fireEvent.click(
      screen.getByRole('button', {
        name: 'Open the conversation of code-reviewer: Review memory and jobs diff',
      }),
    )
    expect(onOpen).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a9', status: 'error' }),
    )
  })

  it('an ended subagent with no description is named by its type, opened by it', () => {
    const onOpen = vi.fn()
    subagents.tree = {
      nodes: [{ ...review, description: undefined, tokens: undefined }],
    }
    render(
      <>
        <ChatRunningChip {...where} />
        <ChatRunningCard {...where} onOpen={onOpen} />
      </>,
    )
    fireEvent.click(screen.getByTestId('chat-running-chip'))
    const row = screen.getByRole('button', {
      name: 'Open the conversation of code-reviewer',
    })
    expect(row).toHaveTextContent('code-reviewercode-reviewer · 3m 15s')
  })

  it('reads in Vietnamese', () => {
    subagents.tree = { nodes: [], ended: [build] }
    renderWithLocale(both(), 'vi')
    const chip = screen.getByTestId('chat-running-chip')
    expect(chip).toHaveTextContent('1 đã xong')
    fireEvent.click(chip)
    expect(screen.getByText('Không có gì đang chạy')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: '1 mục vừa xong' }),
    ).toBeInTheDocument()
  })

  it('chatEnded: the last to end first, one with no end time after, at most the max', () => {
    const many = Array.from({ length: CHAT_ENDED_MAX + 2 }, (_, i) => ({
      ...build,
      id: `c${i}`,
      endTs: at(10 + i),
    }))
    const list = chatEnded(
      [{ ...build, id: 'live', status: undefined }, ...many],
      [running('r1'), { ...review, endTs: undefined }],
    )
    expect(list).toHaveLength(CHAT_ENDED_MAX)
    expect(list[0].key).toBe(`c:c${CHAT_ENDED_MAX + 1}`)
    expect(list.some((e) => e.key === 'c:live' || e.key === 's:r1')).toBe(false)
    expect(
      chatEnded([build], [{ ...review, endTs: undefined }]).map((e) => e.key),
    ).toEqual(['c:b1', 's:a9'])
  })
})
