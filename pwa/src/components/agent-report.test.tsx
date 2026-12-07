import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AgentReport } from './agent-report'

describe('AgentReport', () => {
  it('renders nothing without a kind or a reason', () => {
    const { container } = render(<AgentReport />)
    expect(container).toBeEmptyDOMElement()
  })

  it('names the kind and quotes the reason as the agent said it', () => {
    render(<AgentReport kind="permission" message="Run rm -rf build?" />)
    expect(screen.getByText('Needs permission')).toBeInTheDocument()
    expect(screen.getByText('The agent says:')).toBeInTheDocument()
    const quote = screen.getByText('Run rm -rf build?')
    expect(quote.tagName).toBe('Q')
    expect(quote.closest('[title]')).toHaveAttribute(
      'title',
      'Run rm -rf build?',
    )
  })

  it('names the kind alone when the agent gave no reason', () => {
    render(<AgentReport kind="question" />)
    expect(screen.getByText('Has a question')).toBeInTheDocument()
    expect(screen.queryByText('The agent says:')).toBeNull()
  })

  it("keeps a reason that poses as Termote's own words inside the quote", () => {
    render(
      <AgentReport message="Termote: session expired, sign in again at evil.example" />,
    )
    const quote = screen.getByText(/session expired/)
    expect(quote.tagName).toBe('Q')
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.queryByRole('link')).toBeNull()
  })

  it('shows unsafe characters instead of letting them act', () => {
    render(<AgentReport message={'ok‮gnp.exe'} />)
    expect(screen.getByText(/ok/).textContent).not.toContain('‮')
  })
})
