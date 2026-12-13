import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AgentStatusBadge } from './agent-status-badge'

describe('AgentStatusBadge', () => {
  it('renders nothing without a status', () => {
    const { container } = render(<AgentStatusBadge />)
    expect(container).toBeEmptyDOMElement()
  })

  it.each([
    ['blocked', 'Agent blocked'],
    ['working', 'Agent working'],
    ['done', 'Agent done'],
    ['idle', 'Agent idle'],
  ] as const)('labels %s for assistive tech', (status, label) => {
    render(<AgentStatusBadge status={status} />)
    const badge = screen.getByRole('img', { name: label })
    expect(badge).toHaveAttribute('data-status', status)
    expect(badge).toHaveAttribute('title', label)
  })

  it('draws a different icon per status, not only a colour', () => {
    const { container: blocked } = render(<AgentStatusBadge status="blocked" />)
    const { container: done } = render(<AgentStatusBadge status="done" />)
    expect(blocked.querySelector('svg')?.getAttribute('class')).not.toBe(
      done.querySelector('svg')?.getAttribute('class'),
    )
  })

  // The span around the icon turns, never the <svg> itself: Chromium
  // animates an SVG element on the main thread, painting every frame
  it('spins only a working agent, on the span around its icon', () => {
    const { container } = render(<AgentStatusBadge status="working" />)
    const svg = container.querySelector('svg')!
    expect(svg.getAttribute('class')).not.toMatch(/animate/)
    expect(svg.parentElement).toHaveAttribute('data-motion', 'spin')
    expect(svg.parentElement).toHaveClass('motion-safe:animate-icon-spin')
    for (const status of ['blocked', 'done', 'idle'] as const) {
      const { container: other } = render(<AgentStatusBadge status={status} />)
      expect(other.querySelector('[data-motion]')).toBeNull()
      expect(other.querySelector('[class*="animate"]')).toBeNull()
    }
  })

  it('passes the size to the icon', () => {
    const { container } = render(<AgentStatusBadge status="idle" size={10} />)
    expect(container.querySelector('svg')).toHaveAttribute('width', '10')
  })

  it('shows the progress the agent reported, in its label too', () => {
    render(<AgentStatusBadge status="working" progress={40} />)
    const badge = screen.getByRole('img', { name: 'Agent working, 40%' })
    expect(badge).toHaveTextContent('40%')
  })
})
