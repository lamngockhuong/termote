import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { renderWithLocale } from '../i18n/test-utils'
import { OrchestratorIcon } from './orchestrator-icon'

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
