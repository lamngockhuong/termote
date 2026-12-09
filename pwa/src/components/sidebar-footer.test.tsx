import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Session } from '../types/session'
import { SessionSidebar } from './session-sidebar'
import { SidebarFooter } from './sidebar-footer'

const SESSIONS: Session[] = [
  { id: '1', name: 'Shell', icon: '💻', description: '' },
]

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  })
})

describe('the sidebar footer', () => {
  it('holds the expanded footer under the list', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="1"
        onSelect={() => {}}
        footer={<span>limits</span>}
        railFooter={<span>rail</span>}
      />,
    )
    expect(screen.getByTestId('sidebar-footer')).toHaveTextContent('limits')
    expect(screen.queryByText('rail')).toBeNull()
  })

  it('holds the rail footer when collapsed', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="1"
        onSelect={() => {}}
        isCollapsed
        footer={<span>limits</span>}
        railFooter={<span>rail</span>}
      />,
    )
    expect(screen.getByTestId('sidebar-footer')).toHaveTextContent('rail')
  })

  it('stacks two items in the rail', () => {
    render(
      <SidebarFooter rail>
        <span>limits</span>
        <span>update</span>
      </SidebarFooter>,
    )
    const footer = screen.getByTestId('sidebar-footer')
    expect(footer).toHaveTextContent('limitsupdate')
    expect(footer.className).toContain('flex-col')
  })

  it('has none on a phone, nor without anything to hold', () => {
    const { container } = render(<SidebarFooter>{null}</SidebarFooter>)
    expect(container).toBeEmptyDOMElement()
    render(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="1"
        onSelect={() => {}}
        isMobile
        isOpen
        footer={<span>limits</span>}
      />,
    )
    expect(screen.queryByText('limits')).toBeNull()
  })
})
