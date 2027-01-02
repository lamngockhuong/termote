import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import { resetFilesPersist } from '../utils/files-persist'
import { resetLeaveForTest, setUnsavedDrafts } from '../utils/leave-guard'
import { LeaveDialog } from './leave-dialog'
import { SettingsMenu } from './settings-menu'

const mockLogout = vi.fn(async () => true)
vi.mock('../hooks/use-mux-api', () => ({ logout: () => mockLogout() }))

function renderWithTheme(props = {}) {
  const defaultProps = {
    onOpenAbout: vi.fn(),
    onOpenHelp: vi.fn(),
    onOpenSettings: vi.fn(),
    ...props,
  }
  return {
    ...render(
      <ThemeProvider>
        <SettingsMenu {...defaultProps} />
      </ThemeProvider>,
    ),
    props: defaultProps,
  }
}

// jsdom has no modal dialogs
const stubDialog = () => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
}

describe('SettingsMenu', () => {
  beforeEach(() => {
    vi.clearAllMocks()

    // Mock serviceWorker
    Object.defineProperty(navigator, 'serviceWorker', {
      value: {
        getRegistrations: vi
          .fn()
          .mockResolvedValue([{ unregister: vi.fn().mockResolvedValue(true) }]),
      },
      configurable: true,
      writable: true,
    })

    // Mock caches
    Object.defineProperty(window, 'caches', {
      value: {
        keys: vi.fn().mockResolvedValue(['cache1']),
        delete: vi.fn().mockResolvedValue(true),
      },
      configurable: true,
      writable: true,
    })

    // Mock location.reload
    Object.defineProperty(window, 'location', {
      value: { reload: vi.fn() },
      configurable: true,
      writable: true,
    })
  })

  const open = () =>
    fireEvent.click(screen.getByRole('button', { name: 'More' }))
  const item = (name: string) => screen.getByRole('menuitem', { name })

  it('renders the overflow menu button', () => {
    renderWithTheme()
    expect(screen.getByLabelText('More')).toHaveAttribute(
      'aria-haspopup',
      'menu',
    )
  })

  it('menu is not visible initially', () => {
    renderWithTheme()
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it('opens the menu with the dialogs and no color mode choice', () => {
    renderWithTheme()
    open()
    expect(item('Settings')).toBeInTheDocument()
    expect(item('Help')).toBeInTheDocument()
    expect(item('About')).toBeInTheDocument()
    // The color mode is picked in Settings and the palette
    expect(screen.queryByRole('group', { name: 'Color mode' })).toBeNull()
    expect(screen.queryByRole('menuitemradio')).toBeNull()
  })

  it('names the touch gestures in the help item only in the phone layout', () => {
    renderWithTheme({ gestures: true })
    open()
    expect(item('Help & gestures')).toBeInTheDocument()
    expect(
      screen.queryByRole('menuitem', { name: 'Help' }),
    ).not.toBeInTheDocument()
  })

  it('sets aria-expanded correctly', () => {
    renderWithTheme()
    const btn = screen.getByLabelText('More')
    expect(btn).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(btn)
    expect(btn).toHaveAttribute('aria-expanded', 'true')
  })

  it('closes the menu on second click', () => {
    renderWithTheme()
    open()
    open()
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it.each([
    ['Settings', 'onOpenSettings'],
    ['Help', 'onOpenHelp'],
    ['About', 'onOpenAbout'],
  ] as const)('%s calls %s and closes the menu', (name, callback) => {
    const { props } = renderWithTheme()
    open()
    fireEvent.click(item(name))
    expect(props[callback]).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it('closes the menu on a press outside', () => {
    renderWithTheme()
    open()
    fireEvent.pointerDown(document.body)
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it('stays open on a press inside the menu', () => {
    renderWithTheme()
    open()
    fireEvent.pointerDown(screen.getByRole('menu'))
    expect(screen.getByRole('menu')).toBeInTheDocument()
  })

  it('leaves out font size and Copy link unless given', () => {
    renderWithTheme()
    open()
    expect(screen.queryByText(/Font size/)).not.toBeInTheDocument()
    expect(
      screen.queryByRole('menuitem', { name: 'Copy link' }),
    ).not.toBeInTheDocument()
  })

  it('font size items change the size and keep the menu open', () => {
    const onDecrease = vi.fn()
    const onIncrease = vi.fn()
    renderWithTheme({ fontSize: { value: 14, onDecrease, onIncrease } })
    open()
    expect(
      screen.getByRole('group', { name: 'Font size · 14' }),
    ).toBeInTheDocument()
    fireEvent.click(item('Decrease font size'))
    fireEvent.click(item('Increase font size'))
    expect(onDecrease).toHaveBeenCalledOnce()
    expect(onIncrease).toHaveBeenCalledOnce()
    expect(screen.getByRole('menu')).toBeInTheDocument()
  })

  it('Log out is offered only when given, and calls onLogout', () => {
    const { unmount } = renderWithTheme()
    open()
    expect(
      screen.queryByRole('menuitem', { name: 'Log out' }),
    ).not.toBeInTheDocument()
    unmount()
    const onLogout = vi.fn()
    renderWithTheme({ onLogout })
    open()
    fireEvent.click(item('Log out'))
    expect(onLogout).toHaveBeenCalledTimes(1)
  })

  it('Log out and clear this device is offered only when given, and calls onLogoutClear', () => {
    const name = 'Log out and clear this device'
    const { unmount } = renderWithTheme({ onLogout: vi.fn() })
    open()
    expect(screen.queryByRole('menuitem', { name })).not.toBeInTheDocument()
    unmount()
    const onLogout = vi.fn()
    const onLogoutClear = vi.fn()
    renderWithTheme({ onLogout, onLogoutClear })
    open()
    fireEvent.click(item(name))
    expect(onLogoutClear).toHaveBeenCalledTimes(1)
    expect(onLogout).not.toHaveBeenCalled()
  })

  it('marks the trigger and offers the update when one is available', () => {
    const onOpen = vi.fn()
    renderWithTheme({ updateVersion: '2.5.0', onOpenUpdates: onOpen })
    fireEvent.click(
      screen.getByRole('button', { name: 'More, v2.5.0 available' }),
    )
    fireEvent.click(item('Update to v2.5.0'))
    expect(onOpen).toHaveBeenCalledOnce()
  })

  it('offers no update without one', () => {
    renderWithTheme()
    open()
    expect(screen.queryByRole('menuitem', { name: /Update to/ })).toBeNull()
  })

  it('Copy link calls onCopyLink', () => {
    const onCopyLink = vi.fn()
    renderWithTheme({ onCopyLink })
    open()
    fireEvent.click(item('Copy link'))
    expect(onCopyLink).toHaveBeenCalledOnce()
  })

  it('Open in new window passes Shift for a popup, and is offered only when given', () => {
    const onOpenWindow = vi.fn()
    const { unmount } = renderWithTheme({ onOpenWindow })
    open()
    fireEvent.click(item('Open in new window'), { shiftKey: true })
    expect(onOpenWindow).toHaveBeenCalledWith(
      expect.objectContaining({ shiftKey: true }),
    )
    unmount()
    renderWithTheme()
    open()
    expect(
      screen.queryByRole('menuitem', { name: 'Open in new window' }),
    ).toBeNull()
  })

  it('clears cache and reloads when clear cache button clicked', async () => {
    renderWithTheme()
    fireEvent.click(screen.getByLabelText('More'))
    fireEvent.click(
      screen.getByRole('menuitem', { name: 'Clear cache & reload' }),
    )
    // Shows clearing state
    expect(screen.getByText('Clearing...')).toBeInTheDocument()
    await waitFor(() => {
      expect(window.location.reload).toHaveBeenCalled()
    })
  })

  it('clear cache asks before unsaved changes go, and clears nothing after Cancel', async () => {
    stubDialog()
    localStorage.setItem('termote-sessions', '{}')
    render(<LeaveDialog />)
    setUnsavedDrafts({ dirty: true, lost: false })
    renderWithTheme()
    open()
    fireEvent.click(item('Clear cache & reload'))
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
    await act(async () => {})
    expect(localStorage.getItem('termote-sessions')).toBe('{}')
    expect(mockLogout).not.toHaveBeenCalled()
    expect(window.location.reload).not.toHaveBeenCalled()
    open()
    fireEvent.click(item('Clear cache & reload'))
    fireEvent.click(
      await screen.findByRole('button', { name: 'Continue anyway' }),
    )
    await waitFor(() => expect(window.location.reload).toHaveBeenCalled())
    expect(localStorage.getItem('termote-sessions')).toBeNull()
    resetLeaveForTest()
    resetFilesPersist()
  })

  it('clear cache ends the session on the server before reloading', async () => {
    renderWithTheme()
    open()
    fireEvent.click(item('Clear cache & reload'))
    await waitFor(() => expect(window.location.reload).toHaveBeenCalled())
    expect(mockLogout).toHaveBeenCalledTimes(1)
  })

  it('clear cache removes the drafts, tabs, tab list and hidden workspaces kept on this device', async () => {
    localStorage.setItem('termote-file-drafts:i1:@1:a', '{"v":1,"pane":"@1"}')
    localStorage.setItem('termote-files-tabs:i1:@1', '{"v":1,"pane":"@1"}')
    localStorage.setItem('termote-sessions', '{}')
    localStorage.setItem('termote-hidden-workspaces', '[]')
    localStorage.setItem('termote-settings', '{}')
    renderWithTheme()
    open()
    fireEvent.click(item('Clear cache & reload'))
    await waitFor(() => expect(window.location.reload).toHaveBeenCalled())
    expect(localStorage.getItem('termote-file-drafts:i1:@1:a')).toBeNull()
    expect(localStorage.getItem('termote-files-tabs:i1:@1')).toBeNull()
    expect(localStorage.getItem('termote-sessions')).toBeNull()
    expect(localStorage.getItem('termote-hidden-workspaces')).toBeNull()
    expect(localStorage.getItem('termote-settings')).toBe('{}')
    localStorage.clear()
    resetFilesPersist()
  })

  it('clear cache removes the kept drafts even when the service worker cannot be listed', async () => {
    localStorage.setItem('termote-file-drafts:i1:@1:a', '{"v":1,"pane":"@1"}')
    vi.mocked(navigator.serviceWorker.getRegistrations).mockRejectedValueOnce(
      new Error('SecurityError'),
    )
    renderWithTheme()
    open()
    fireEvent.click(item('Clear cache & reload'))
    await waitFor(() => expect(window.location.reload).toHaveBeenCalled())
    expect(localStorage.getItem('termote-file-drafts:i1:@1:a')).toBeNull()
    expect(mockLogout).toHaveBeenCalledTimes(1)
  })

  it('clear cache still ends the session when the caches cannot be listed', async () => {
    vi.mocked(caches.keys).mockRejectedValueOnce(new Error('SecurityError'))
    renderWithTheme()
    open()
    fireEvent.click(item('Clear cache & reload'))
    await waitFor(() => expect(window.location.reload).toHaveBeenCalled())
    expect(mockLogout).toHaveBeenCalledTimes(1)
  })

  it('clear cache still reloads when the logout fails', async () => {
    mockLogout.mockRejectedValueOnce(new Error('offline'))
    renderWithTheme()
    open()
    fireEvent.click(item('Clear cache & reload'))
    await waitFor(() => expect(window.location.reload).toHaveBeenCalled())
  })

  it('disables clear cache button while clearing', async () => {
    renderWithTheme()
    fireEvent.click(screen.getByLabelText('More'))
    const clearBtn = screen.getByRole('menuitem', {
      name: 'Clear cache & reload',
    })
    fireEvent.click(clearBtn)
    const clearingBtn = screen.getByRole('menuitem', { name: 'Clearing...' })
    expect(clearingBtn).toBeDisabled()
  })

  it('handles missing serviceWorker gracefully (sw returns empty registrations)', async () => {
    Object.defineProperty(navigator, 'serviceWorker', {
      value: { getRegistrations: vi.fn().mockResolvedValue([]) },
      configurable: true,
      writable: true,
    })
    renderWithTheme()
    fireEvent.click(screen.getByLabelText('More'))
    fireEvent.click(
      screen.getByRole('menuitem', { name: 'Clear cache & reload' }),
    )
    await waitFor(() => {
      expect(window.location.reload).toHaveBeenCalled()
    })
  })

  it('handles missing caches gracefully (caches returns empty list)', async () => {
    Object.defineProperty(window, 'caches', {
      value: { keys: vi.fn().mockResolvedValue([]), delete: vi.fn() },
      configurable: true,
      writable: true,
    })
    renderWithTheme()
    fireEvent.click(screen.getByLabelText('More'))
    fireEvent.click(
      screen.getByRole('menuitem', { name: 'Clear cache & reload' }),
    )
    await waitFor(() => {
      expect(window.location.reload).toHaveBeenCalled()
    })
  })

  it('handles absence of serviceWorker API gracefully', async () => {
    // Remove serviceWorker from navigator to hit the false branch of `'serviceWorker' in navigator`
    const descriptor = Object.getOwnPropertyDescriptor(
      navigator,
      'serviceWorker',
    )
    Reflect.deleteProperty(navigator, 'serviceWorker')
    renderWithTheme()
    fireEvent.click(screen.getByLabelText('More'))
    fireEvent.click(
      screen.getByRole('menuitem', { name: 'Clear cache & reload' }),
    )
    await waitFor(() => {
      expect(window.location.reload).toHaveBeenCalled()
    })
    // Restore
    if (descriptor) {
      Object.defineProperty(navigator, 'serviceWorker', descriptor)
    }
  })

  it('handles absence of caches API gracefully (false branch of caches in window)', async () => {
    // Remove caches from window to hit the false branch of `'caches' in window`
    const descriptor = Object.getOwnPropertyDescriptor(window, 'caches')
    Reflect.deleteProperty(
      window as typeof window & { caches?: unknown },
      'caches',
    )
    renderWithTheme()
    fireEvent.click(screen.getByLabelText('More'))
    fireEvent.click(
      screen.getByRole('menuitem', { name: 'Clear cache & reload' }),
    )
    await waitFor(() => {
      expect(window.location.reload).toHaveBeenCalled()
    })
    // Restore
    if (descriptor) {
      Object.defineProperty(window, 'caches', descriptor)
    }
  })
})
