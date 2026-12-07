import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { renderWithLocale } from '../i18n/test-utils'
import { EmptyMachine } from './empty-machine'

describe('EmptyMachine', () => {
  it('offers a new group where the backend groups sessions', () => {
    const onNewGroup = vi.fn()
    const onNewSession = vi.fn()
    render(
      <EmptyMachine
        noun="workspace"
        onNewGroup={onNewGroup}
        onNewSession={onNewSession}
      />,
    )
    expect(screen.getByText('No workspace yet')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'New workspace' }))
    expect(onNewGroup).toHaveBeenCalledOnce()
    expect(
      screen.queryByRole('button', { name: 'New session' }),
    ).not.toBeInTheDocument()
  })

  it('offers a new session without groups', () => {
    const onNewSession = vi.fn()
    render(<EmptyMachine noun="tmux session" onNewSession={onNewSession} />)
    fireEvent.click(screen.getByRole('button', { name: 'New session' }))
    expect(onNewSession).toHaveBeenCalledOnce()
  })

  it('offers nothing to a view-only device', () => {
    render(<EmptyMachine noun="workspace" />)
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
    expect(
      screen.getByText('Sessions started on the server show up here.'),
    ).toBeInTheDocument()
  })

  it('reads in Vietnamese', () => {
    renderWithLocale(
      <EmptyMachine noun="workspace" onNewGroup={vi.fn()} />,
      'vi',
    )
    expect(screen.getByText('Chưa có workspace nào')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Tạo workspace' }),
    ).toBeInTheDocument()
  })
})
