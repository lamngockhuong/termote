import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { SessionPane } from '../types/session'
import type { Orchestration } from '../utils/orchestrators'
import { PaneStrip } from './pane-strip'

const orch = vi.hoisted(() => ({ map: new Map<string, Orchestration>() }))
vi.mock('../hooks/use-jobs', () => ({ useOrchestrators: () => orch.map }))

const PANES: SessionPane[] = [
  { id: 'p1', label: 'claude', hasAgent: true, agentStatus: 'working' },
  { id: 'p2', label: 'logs', hasAgent: false },
]

describe('PaneStrip', () => {
  it('renders nothing for a single pane', () => {
    const { container } = render(
      <PaneStrip panes={[PANES[0]]} activePaneId="p1" onSelect={vi.fn()} />,
    )
    expect(container).toBeEmptyDOMElement()
  })

  it('lists panes with their badge and marks the streamed one', () => {
    render(<PaneStrip panes={PANES} activePaneId="p2" onSelect={vi.fn()} />)
    const group = screen.getByRole('group', { name: 'Panes' })
    const buttons = within(group).getAllByRole('button')
    expect(buttons.map((b) => b.textContent)).toEqual(['claude', 'logs'])
    expect(buttons[0]).toHaveAttribute('aria-pressed', 'false')
    expect(buttons[1]).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('img', { name: 'Agent working' })).toBeVisible()
  })

  it('shows the metadata of a pane after its label, as text', () => {
    render(
      <PaneStrip
        panes={[
          { ...PANES[0], meta: [{ key: 'env', value: '<b>dev</b>' }] },
          PANES[1],
        ]}
        activePaneId="p1"
        onSelect={vi.fn()}
      />,
    )
    const [claude] = within(
      screen.getByRole('group', { name: 'Panes' }),
    ).getAllByRole('button')
    expect(claude).toHaveTextContent('claudeenv: <b>dev</b>')
    expect(claude.querySelector('b')).toBeNull()
  })

  it('shows the hidden characters of a label and a command', () => {
    render(
      <PaneStrip
        panes={[
          { ...PANES[0], label: 'cla\u202eude' },
          { ...PANES[1], command: 'vi\u202em' },
        ]}
        activePaneId="p1"
        onSelect={vi.fn()}
      />,
    )
    expect(screen.getByText('cla⟨U+202E⟩ude')).toBeInTheDocument()
    expect(screen.getByText('vi⟨U+202E⟩m')).toBeInTheDocument()
  })

  it('shows each command under its label, all buttons as tall', () => {
    render(
      <PaneStrip
        panes={[
          { ...PANES[0], command: 'claude' },
          { ...PANES[1], command: 'vim' },
          { id: 'p3', label: 'Pane 3', hasAgent: false },
        ]}
        activePaneId="p1"
        onSelect={vi.fn()}
      />,
    )
    const buttons = within(
      screen.getByRole('group', { name: 'Panes' }),
    ).getAllByRole('button')
    // A command equal to the label is not repeated
    expect(buttons.map((b) => b.textContent)).toEqual([
      'claude',
      'logsvim',
      'Pane 3',
    ])
    for (const b of buttons) expect(b).toHaveClass('h-9')
  })

  it('keeps one line without commands', () => {
    render(<PaneStrip panes={PANES} activePaneId="p1" onSelect={vi.fn()} />)
    for (const b of screen.getAllByRole('button')) expect(b).toHaveClass('h-7')
  })

  it('selects a pane on click', () => {
    const onSelect = vi.fn()
    render(<PaneStrip panes={PANES} activePaneId="p1" onSelect={onSelect} />)
    fireEvent.click(screen.getByRole('button', { name: 'logs' }))
    expect(onSelect).toHaveBeenCalledWith('p2')
  })

  it('has no close buttons without onClose', () => {
    render(<PaneStrip panes={PANES} activePaneId="p1" onSelect={vi.fn()} />)
    expect(screen.queryByRole('button', { name: /^Close pane/ })).toBeNull()
  })

  it('asks to close a pane without selecting it', () => {
    const onSelect = vi.fn()
    const onClose = vi.fn()
    render(
      <PaneStrip
        panes={PANES}
        activePaneId="p1"
        onSelect={onSelect}
        onClose={onClose}
      />,
    )
    const group = screen.getByRole('group', { name: 'Panes' })
    expect(
      within(group)
        .getAllByRole('button', { name: /^Close pane/ })
        .map((b) => b.getAttribute('aria-label')),
    ).toEqual(['Close pane claude', 'Close pane logs'])
    fireEvent.click(screen.getByRole('button', { name: 'Close pane logs' }))
    expect(onClose).toHaveBeenCalledWith('p2')
    expect(onSelect).not.toHaveBeenCalled()
  })
})

describe('PaneStrip without onSelect', () => {
  it('shows the panes, none of them pickable', () => {
    render(<PaneStrip panes={PANES} activePaneId="p1" />)
    const buttons = within(
      screen.getByRole('group', { name: 'Panes' }),
    ).getAllByRole('button')
    expect(buttons).toHaveLength(2)
    for (const b of buttons) expect(b).toBeDisabled()
    fireEvent.click(buttons[1])
    expect(buttons[0]).toHaveAttribute('aria-pressed', 'true')
  })
})

describe('PaneStrip orchestrators', () => {
  it("marks an orchestrator's pane between its button and its close button", () => {
    orch.map = new Map([['p1', { jobs: ['j1'], asks: [], remote: 0 }]])
    const onOpenOrchestrator = vi.fn()
    const onSelect = vi.fn()
    render(
      <PaneStrip
        panes={PANES}
        activePaneId="p1"
        onSelect={onSelect}
        onClose={vi.fn()}
        onOpenOrchestrator={onOpenOrchestrator}
      />,
    )
    const group = screen.getByRole('group', { name: 'Panes' })
    const names = within(group)
      .getAllByRole('button')
      .map((b) => b.getAttribute('aria-label') ?? b.textContent)
    expect(names).toEqual([
      'claude',
      'Orchestrator: 1 job. Show its jobs in the Plan',
      'Close pane claude',
      'logs',
      'Close pane logs',
    ])
    fireEvent.click(screen.getByTestId('orchestrator-icon'))
    expect(onOpenOrchestrator).toHaveBeenCalledWith('p1')
    expect(onSelect).not.toHaveBeenCalled()
    orch.map = new Map()
  })

  it('marks a pane of a strip without close buttons too', () => {
    orch.map = new Map([['p1', { jobs: [], asks: ['Q1'], remote: 0 }]])
    render(
      <PaneStrip
        panes={PANES}
        activePaneId="p1"
        onOpenOrchestrator={vi.fn()}
      />,
    )
    expect(screen.getByTestId('orchestrator-icon')).toHaveClass('mr-1.5')
    orch.map = new Map()
  })

  it('shows no mark without a way to open the Plan', () => {
    orch.map = new Map([['p1', { jobs: ['j1'], asks: [], remote: 0 }]])
    render(<PaneStrip panes={PANES} activePaneId="p1" onSelect={vi.fn()} />)
    expect(screen.queryByTestId('orchestrator-icon')).toBeNull()
    orch.map = new Map()
  })
})
