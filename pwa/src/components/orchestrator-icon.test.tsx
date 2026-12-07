import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { renderWithLocale } from '../i18n/test-utils'
import {
  mergeOrchestrations,
  OrchestratorChip,
  OrchestratorIcon,
  OrchestratorTabMark,
} from './orchestrator-icon'

const ORCH = { jobs: ['a', 'b'], asks: ['Q1'], remote: 0 }

describe('OrchestratorIcon', () => {
  it('says what the pane orchestrates, and opens its Plan', () => {
    const onOpen = vi.fn()
    render(<OrchestratorIcon orchestration={ORCH} onOpen={onOpen} />)
    const icon = screen.getByRole('button', {
      name: 'Orchestrator: 2 jobs · 1 question waiting. Show its jobs in the Plan',
    })
    expect(icon).toHaveAttribute(
      'title',
      'Orchestrator: 2 jobs · 1 question waiting',
    )
    fireEvent.click(icon)
    expect(onOpen).toHaveBeenCalledTimes(1)
  })

  it('counts the jobs on machines on a line of their own, and leaves out none', () => {
    render(
      <OrchestratorIcon
        orchestration={{ jobs: ['a'], asks: [], remote: 2 }}
        onOpen={vi.fn()}
      />,
    )
    expect(screen.getByRole('button')).toHaveAttribute(
      'title',
      'Orchestrator: 1 job · 2 jobs on other machines',
    )
  })

  it('speaks Vietnamese', () => {
    renderWithLocale(
      <OrchestratorIcon
        orchestration={{ jobs: ['a'], asks: ['Q1', 'Q2'], remote: 1 }}
        onOpen={vi.fn()}
      />,
      'vi',
    )
    expect(screen.getByRole('button')).toHaveAttribute(
      'title',
      'Orchestrator: 1 việc · 2 câu hỏi đang chờ · 1 việc trên máy khác',
    )
  })
})

describe('mergeOrchestrations', () => {
  it("adds up several panes' holdings, none when no pane orchestrates", () => {
    expect(
      mergeOrchestrations([
        { jobs: ['a'], asks: [], remote: 1 },
        undefined,
        { jobs: ['b'], asks: ['Q1'], remote: 2 },
      ]),
    ).toEqual({ jobs: ['a', 'b'], asks: ['Q1'], remote: 3 })
    // One made it, the other started it: one job
    expect(
      mergeOrchestrations([
        { jobs: ['a'], asks: ['Q1'], remote: 0 },
        { jobs: ['a', 'b'], asks: ['Q1'], remote: 0 },
      ]),
    ).toEqual({ jobs: ['a', 'b'], asks: ['Q1'], remote: 0 })
    expect(mergeOrchestrations([undefined])).toBeUndefined()
    expect(mergeOrchestrations([])).toBeUndefined()
  })
})

describe('OrchestratorChip', () => {
  it('is a button of its own that opens, without the click going further', () => {
    const onOpen = vi.fn()
    const outer = vi.fn()
    render(
      <div onClick={outer}>
        <OrchestratorChip label="Assigned by a/b" onOpen={onOpen} testId="c">
          a/b
        </OrchestratorChip>
      </div>,
    )
    const chip = screen.getByRole('button', { name: 'Assigned by a/b' })
    expect(chip).toHaveAttribute('title', 'Assigned by a/b')
    expect(chip).toHaveTextContent('a/b')
    fireEvent.click(chip)
    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(outer).not.toHaveBeenCalled()
  })

  it('only shows, its label for a screen reader, without onOpen', () => {
    render(
      <OrchestratorChip label="Assigned by a/b" testId="c" className="x">
        a/b
      </OrchestratorChip>,
    )
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.getByTestId('c')).toHaveClass('x')
    expect(screen.getByText('Assigned by a/b')).toHaveClass('sr-only')
  })
})

describe('OrchestratorTabMark', () => {
  it('names what the tab orchestrates, as an image inside the tab', () => {
    render(<OrchestratorTabMark orchestration={ORCH} />)
    const mark = screen.getByRole('img', {
      name: 'Orchestrator: 2 jobs · 1 question waiting',
    })
    expect(mark).toHaveAttribute(
      'title',
      'Orchestrator: 2 jobs · 1 question waiting',
    )
  })
})
