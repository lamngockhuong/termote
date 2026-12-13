import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import { ChatBackgroundBar, ChatBackgroundBarView } from './chat-background-bar'

const activity = vi.hoisted(() => ({
  value: {} as {
    activity: { background?: string } | undefined
    dialog: boolean
  },
}))
vi.mock('../hooks/use-agent-prompt', () => ({
  useAgentActivity: () => activity.value,
}))
const subagents = vi.hoisted(() => ({
  tree: undefined as { nodes: never[]; endedCalls?: string[] } | undefined,
  open: [] as boolean[],
}))
vi.mock('../hooks/use-subagents', () => ({
  useSubagents: (_pane: string, open: boolean) => {
    subagents.open.push(open)
    return { tree: subagents.tree, error: false }
  },
}))

describe('ChatBackgroundBarView', () => {
  const now = Date.now()
  const jobs = [
    { id: 't3', label: 'Run the integration suite', since: now - 75_000 },
    { id: 't1', label: 'pnpm build', since: now - 5_000 },
  ]

  it('names the newest job and how long it runs, the rest on a press', () => {
    render(<ChatBackgroundBarView what="2 shells" jobs={jobs} />)
    expect(screen.getByText('2 shells running')).toBeInTheDocument()
    expect(screen.getByText('Run the integration suite')).toBeInTheDocument()
    expect(screen.getByText('1m 15s')).toBeInTheDocument()
    expect(screen.queryByText('pnpm build')).toBeNull()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Turn done · 2 shells still running',
    )
    fireEvent.click(screen.getByRole('button', { expanded: false }))
    expect(screen.getByText('pnpm build')).toBeInTheDocument()
  })

  it('is one line without a list for one job, or none named', () => {
    const { rerender } = render(
      <ChatBackgroundBarView what="1 shell" jobs={jobs.slice(0, 1)} />,
    )
    expect(screen.getByRole('button')).toBeDisabled()
    rerender(<ChatBackgroundBarView what="1 monitor" jobs={[]} />)
    expect(screen.getByText('1 monitor running')).toBeInTheDocument()
  })

  it('says what the turn left running, in the reader language', () => {
    renderWithLocale(
      <ChatBackgroundBarView what="1 shell, 1 monitor" jobs={[]} />,
      'vi',
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Đã xong lượt · 1 shell, 1 monitor vẫn đang chạy',
    )
  })
})

describe('ChatBackgroundBar', () => {
  const entries: TranscriptEntry[] = [
    {
      id: 'a',
      role: 'assistant',
      parts: [
        { kind: 'tool', tool: 'Bash', input: 'tail -f log', background: true },
      ],
    },
  ]
  const bar = () => (
    <ChatBackgroundBar paneId="%1" status="idle" entries={entries} />
  )

  it('names the transcript jobs the terminal counts', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    subagents.tree = { nodes: [] }
    render(bar())
    expect(screen.getByText('1 shell running')).toBeInTheDocument()
    // No start time in the transcript: no elapsed time
    expect(screen.getByText('tail -f log').parentElement).not.toHaveTextContent(
      /\d+s/,
    )
  })

  it('names none until the server says which have ended, then not those', () => {
    activity.value = { activity: { background: '1 shell' }, dialog: false }
    subagents.tree = undefined
    const ended: TranscriptEntry = {
      id: 'b',
      role: 'assistant',
      parts: [
        {
          kind: 'tool',
          tool: 'Bash',
          toolId: 't9',
          input: 'pnpm lint',
          background: true,
        },
      ],
    }
    const view = () => (
      <ChatBackgroundBar
        paneId="%1"
        status="idle"
        entries={[...entries, ended]}
      />
    )
    const { rerender } = render(view())
    expect(screen.getByText('1 shell running')).toBeInTheDocument()
    expect(screen.queryByText('pnpm lint')).toBeNull()
    expect(screen.queryByText('tail -f log')).toBeNull()
    subagents.tree = { nodes: [], endedCalls: ['t9'] }
    rerender(view())
    expect(screen.queryByText('pnpm lint')).toBeNull()
    expect(screen.getByText('tail -f log')).toBeInTheDocument()
  })

  it('shows nothing while nothing runs or a dialog asks', () => {
    activity.value = { activity: undefined, dialog: false }
    subagents.open = []
    const { container, rerender } = render(bar())
    expect(container).toBeEmptyDOMElement()
    // Nothing runs: the server is not asked
    expect(subagents.open).not.toContain(true)
    activity.value = { activity: { background: '1 shell' }, dialog: true }
    rerender(bar())
    expect(container).toBeEmptyDOMElement()
  })
})
