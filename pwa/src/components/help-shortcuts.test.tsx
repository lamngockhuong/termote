import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { resetAllShortcuts, setShortcut } from '../hooks/use-shortcuts'
import type { AppCommand } from '../utils/app-commands'
import { HelpShortcuts } from './help-shortcuts'

const COMMANDS: AppCommand[] = [
  {
    id: 'app.about',
    title: 'tasks.command.about',
    category: 'tasks.category.app',
    defaultKey: 'F1',
    run: vi.fn(),
  },
  {
    id: 'app.help',
    title: 'tasks.command.help',
    category: 'tasks.category.app',
    run: vi.fn(),
  },
]

// The row of a description: its keys and notes are in the same <li>
function rowOf(text: string): HTMLElement {
  return screen.getByText(text).closest('li') as HTMLElement
}

afterEach(() => {
  act(() => resetAllShortcuts())
})

describe('HelpShortcuts', () => {
  it('lists the commands, the fixed keys and then the editor keymap', async () => {
    render(<HelpShortcuts commands={COMMANDS} />)
    expect(screen.getByRole('region', { name: 'App' })).toBeInTheDocument()
    expect(rowOf('About Termote')).toHaveTextContent('F1')
    expect(rowOf('Show help')).toHaveTextContent('No key')
    const tabs = screen.getByRole('region', { name: 'On a session tab' })
    expect(tabs).toHaveTextContent('cannot be changed')
    expect(
      tabs.querySelector('a[href$="#keys-on-the-session-tabs"]'),
    ).not.toBeNull()
    expect(screen.getByText('Loading the editor keys…')).toBeInTheDocument()
    expect(await screen.findByText('Undo')).toBeInTheDocument()
    expect(
      screen.queryByText('Loading the editor keys…'),
    ).not.toBeInTheDocument()
    expect(
      screen.getByText("Vim mode (Settings > Files) has Vim's own keys."),
    ).toBeInTheDocument()
  })

  it('marks a key the user set, as soon as it is set', async () => {
    render(<HelpShortcuts commands={COMMANDS} />)
    await screen.findByText('Undo')
    act(() => setShortcut('app.about', { key: 'Mod+Shift+A' }))
    expect(rowOf('About Termote')).toHaveTextContent('Ctrl+Shift+A')
    expect(rowOf('About Termote')).toHaveTextContent('changed, default: F1')
    act(() => setShortcut('app.help', { key: 'F2' }))
    expect(rowOf('Show help')).toHaveTextContent('F2')
    expect(rowOf('Show help')).toHaveTextContent(/changed$/)
  })

  it('shows no key for a removed key, and who took a default key', async () => {
    render(<HelpShortcuts commands={COMMANDS} />)
    await screen.findByText('Undo')
    act(() => setShortcut('app.help', { key: 'F1' }))
    expect(rowOf('About Termote')).toHaveTextContent('No key')
    expect(rowOf('About Termote')).toHaveTextContent(
      'Replaced by your shortcut for Show help',
    )
    act(() => setShortcut('app.help', { key: null }))
    expect(rowOf('Show help')).toHaveTextContent('No key')
  })

  it('filters by name or by key', async () => {
    render(<HelpShortcuts commands={COMMANDS} />)
    await screen.findByText('Undo')
    const box = screen.getByRole('searchbox', { name: 'Filter shortcuts' })
    fireEvent.change(box, { target: { value: 'rename the tab' } })
    expect(screen.getAllByRole('listitem')).toHaveLength(1)
    expect(screen.getByText('Rename the tab')).toBeInTheDocument()
    fireEvent.change(box, { target: { value: 'f1' } })
    expect(screen.getByText('About Termote')).toBeInTheDocument()
    expect(screen.queryByText('Show help')).not.toBeInTheDocument()
    fireEvent.change(box, { target: { value: 'nothing has this' } })
    expect(screen.getByText('No shortcut matches.')).toBeInTheDocument()
  })

  it('opens the settings from its button, and has none without them', () => {
    const onOpen = vi.fn()
    const { rerender } = render(
      <HelpShortcuts commands={COMMANDS} onOpenSettings={onOpen} />,
    )
    fireEvent.click(
      screen.getByRole('button', { name: 'Change keys in Settings' }),
    )
    expect(onOpen).toHaveBeenCalledTimes(1)
    rerender(<HelpShortcuts commands={COMMANDS} />)
    expect(
      screen.queryByRole('button', { name: 'Change keys in Settings' }),
    ).not.toBeInTheDocument()
  })

  it('lists only the fixed keys without commands', () => {
    render(<HelpShortcuts />)
    expect(screen.queryByRole('region', { name: 'App' })).toBeNull()
    expect(
      screen.getByRole('region', { name: 'In the palette' }),
    ).toBeInTheDocument()
  })

  it('stops reading the editor keymap once gone', async () => {
    const error = vi.spyOn(console, 'error')
    const { unmount } = render(<HelpShortcuts />)
    unmount()
    await act(() => import('../utils/editor-shortcuts'))
    expect(error).not.toHaveBeenCalled()
    error.mockRestore()
  })
})
