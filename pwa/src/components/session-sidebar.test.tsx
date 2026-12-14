import {
  act,
  createEvent,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import type { Session, SessionGroup } from '../types/session'
import {
  moveProblem,
  reorderPausedHint,
  SessionSidebar,
} from './session-sidebar'

vi.mock('./icon-picker', () => ({
  IconPicker: ({
    value,
    onChange,
    auto,
    onAuto,
  }: {
    value: string
    onChange: (v: string) => void
    auto?: boolean
    onAuto?: () => void
  }) => (
    <>
      <button
        data-testid="icon-picker"
        data-auto={auto ? 'true' : 'false'}
        onClick={() => onChange('🚀')}
      >
        {value}
      </button>
      {onAuto && (
        <button data-testid="icon-auto" onClick={onAuto}>
          auto
        </button>
      )}
    </>
  ),
}))

vi.mock('./swipeable-session-item', () => ({
  SwipeableSessionItem: ({
    session,
    isActive,
    onSelect,
    onEdit,
    onRemove,
    children,
    surfaceClassName,
  }: {
    session: Session
    isActive: boolean
    onSelect?: () => void
    onEdit: () => void
    onRemove: () => void
    canRemove: boolean
    canEdit: boolean
    children?: ReactNode
    surfaceClassName?: string
  }) => (
    <div
      data-testid={`swipeable-${session.id}`}
      data-active={isActive}
      data-surface={surfaceClassName}
      aria-current={children || !isActive ? undefined : 'true'}
    >
      {children ?? <span>{session.name}</span>}
      <button onClick={onSelect}>Select</button>
      <button onClick={onEdit}>Edit</button>
      <button onClick={onRemove}>Remove</button>
    </div>
  ),
}))

// jsdom has no modal <dialog>; the mobile list is a Sheet.
beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  // scrollIntoView not available in jsdom
  Element.prototype.scrollIntoView = vi.fn()
})

const SESSIONS: Session[] = [
  { id: '1', name: 'Shell', icon: '💻', description: 'Terminal' },
  { id: '2', name: 'Dev', icon: '🔧', description: 'Dev session' },
]

const SINGLE_SESSION: Session[] = [
  { id: '1', name: 'Shell', icon: '💻', description: 'Terminal' },
]

describe('SessionSidebar — desktop expanded (default)', () => {
  let onSelect: (...args: any[]) => any

  let onAdd: (...args: any[]) => any

  let onRemove: (...args: any[]) => any

  let onUpdate: (...args: any[]) => any

  let onToggleCollapse: (...args: any[]) => any

  beforeEach(() => {
    onSelect = vi.fn()
    onAdd = vi.fn()
    onRemove = vi.fn()
    onUpdate = vi.fn()
    onToggleCollapse = vi.fn()
  })

  function renderDesktop(sessions = SESSIONS, overrides = {}) {
    return render(
      <SessionSidebar
        sessions={sessions}
        activeId="1"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={onRemove}
        onUpdate={onUpdate}
        onToggleCollapse={onToggleCollapse}
        {...overrides}
      />,
    )
  }

  it('renders session names in desktop expanded view', () => {
    renderDesktop()
    expect(screen.getByText('Shell')).toBeInTheDocument()
    expect(screen.getByText('Dev')).toBeInTheDocument()
  })

  it('fades in a session added later, and fades a closed one out', () => {
    // The rows' transition, as the stylesheet gives it in a browser
    const real = window.getComputedStyle
    const style = vi
      .spyOn(window, 'getComputedStyle')
      .mockImplementation((el) =>
        el.classList.contains('duration-(--duration-base)')
          ? ({
              transitionDuration: '0.2s',
              transitionDelay: '0s',
            } as CSSStyleDeclaration)
          : real(el),
      )
    // The wrapper of a row, which carries its motion
    const row = (name: string) =>
      screen
        .getByText(name)
        .closest(
          '[class*="transition-[opacity,translate,scale]"]',
        ) as HTMLElement
    const added: Session = {
      id: '3',
      name: 'Added',
      icon: '🆕',
      description: '',
    }
    const { rerender } = renderDesktop()
    const props = {
      activeId: '1',
      onSelect,
      onAdd,
      onRemove,
      onUpdate,
      onToggleCollapse,
    }
    rerender(<SessionSidebar sessions={[...SESSIONS, added]} {...props} />)
    expect(row('Added')).toHaveClass('motion-safe:starting:opacity-0')
    expect(row('Shell')).not.toHaveClass('motion-safe:starting:opacity-0')
    rerender(<SessionSidebar sessions={[SESSIONS[0], added]} {...props} />)
    const leaving = row('Dev')
    expect(leaving).toHaveAttribute('data-leaving', 'true')
    expect(leaving).toHaveAttribute('inert')
    expect(leaving).toHaveClass('pointer-events-none', 'opacity-0')
    act(() => {
      leaving.dispatchEvent(new Event('transitionend'))
    })
    expect(screen.queryByText('Dev')).toBeNull()
    style.mockRestore()
  })

  it('shrinks a session row a little while pressed', () => {
    renderDesktop()
    expect(screen.getByText('Shell').closest('.group')).toHaveClass(
      'motion-safe:active:scale-[0.98]',
    )
  })

  it('keeps its content below the status bar', () => {
    renderDesktop()
    expect(screen.getByRole('complementary')).toHaveClass(
      'pt-[env(safe-area-inset-top)]',
      'ipad-window:pt-9',
    )
  })

  it('makes its top row the title bar’s left part, clear of the controls', () => {
    renderDesktop()
    const row = screen
      .getByRole('button', { name: 'Collapse sidebar' })
      .closest('[data-titlebar]')
    expect(row).toHaveClass(
      'h-12',
      'wco:pl-[max(0.75rem,var(--titlebar-left))]',
    )
  })

  it('renders collapse button', () => {
    renderDesktop()
    expect(
      screen.getByRole('button', { name: 'Collapse sidebar' }),
    ).toBeInTheDocument()
  })

  it('heads the expanded sidebar with the brand', () => {
    renderDesktop()
    const mark = screen.getByTestId('brand-mark')
    expect(mark.parentElement).toHaveTextContent(/^Termote$/)
    // Beside the work, it blinks only when pointed at
    expect(mark).toHaveClass('owl-blink-hover')
  })

  it('keeps the header buttons inside a narrow sidebar, dropping the name', () => {
    renderDesktop()
    const name = screen.getByTestId('brand-mark').nextElementSibling
    // Too narrow for the name and every button: the name goes, the mark stays
    expect(name).toHaveTextContent(/^Termote$/)
    expect(name).toHaveClass('truncate', '@max-[15rem]:hidden')
    expect(name?.parentElement).toHaveClass('min-w-0')
    expect(name?.closest('[data-titlebar]')).toHaveClass('@container')
    // The buttons never shrink, so collapse stays left of the resize line
    const collapse = screen.getByRole('button', { name: 'Collapse sidebar' })
    expect(collapse.parentElement).toHaveClass('shrink-0')
  })

  it('opens the agent overview from its button, pressed while open', () => {
    const onOpenOverview = vi.fn()
    const { rerender } = renderDesktop(SESSIONS, { onOpenOverview })
    const button = screen.getByRole('button', { name: 'Agent overview' })
    expect(button).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(button)
    expect(onOpenOverview).toHaveBeenCalled()
    rerender(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="1"
        onSelect={onSelect}
        onOpenOverview={onOpenOverview}
        overviewOpen
        isCollapsed
      />,
    )
    expect(
      screen.getByRole('button', { name: 'Agent overview' }),
    ).toHaveAttribute('aria-pressed', 'true')
  })

  it('has no overview button without the overview', () => {
    renderDesktop()
    expect(screen.queryByRole('button', { name: 'Agent overview' })).toBeNull()
  })

  it('calls onToggleCollapse when collapse button clicked', () => {
    renderDesktop()
    fireEvent.click(screen.getByRole('button', { name: 'Collapse sidebar' }))
    expect(onToggleCollapse).toHaveBeenCalled()
  })

  it('calls onSelect when session clicked', () => {
    renderDesktop()
    // find "Shell" button (session button, not icon)
    const sessionBtn = screen
      .getAllByRole('button')
      .find(
        (b) => b.textContent?.includes('Shell') && !b.closest('[data-testid]'),
      )!
    fireEvent.click(sessionBtn)
    expect(onSelect).toHaveBeenCalledWith('1')
  })

  it('marks the active session', () => {
    renderDesktop()
    const active = screen.getByRole('button', { current: true })
    expect(active).toHaveTextContent('Shell')
    expect(active.parentElement).toHaveClass('bg-accent-soft')
    const dev = screen.getByText('Dev').closest('button')!
    expect(dev).not.toHaveAttribute('aria-current')
    expect(dev.parentElement).not.toHaveClass('bg-accent-soft')
  })

  it('shows what runs in a session under its name', () => {
    renderDesktop([{ ...SESSIONS[0], commands: ['bash', 'vim'] }, SESSIONS[1]])
    const shell = screen.getByText('Shell').closest('button')!
    expect(shell).toHaveTextContent('Shellbash, vim')
    expect(shell).toHaveClass('min-h-9')
    const dev = screen.getByText('Dev').closest('button')!
    expect(dev).toHaveTextContent(/^🔧Dev$/)
    expect(dev).toHaveClass('h-9')
  })

  it("shows a one-pane tab's pane name and metadata under its name", () => {
    const meta = [{ key: 'env', value: '<b>dev</b>' }]
    renderDesktop([
      {
        ...SESSIONS[0],
        panes: [{ id: 'p1', label: 'api', name: 'api', meta, hasAgent: false }],
      },
      {
        ...SESSIONS[1],
        // Two panes: the pane strip shows them, not the list
        panes: [
          { id: 'p2', label: 'x', name: 'x', hasAgent: false },
          { id: 'p3', label: 'y', hasAgent: false },
        ],
      },
    ])
    const shell = screen.getByText('Shell').closest('button')!
    expect(shell).toHaveTextContent('Shellapienv: <b>dev</b>')
    expect(shell).toHaveClass('min-h-9')
    expect(shell.querySelector('b')).toBeNull()
    expect(screen.getByText('Dev').closest('button')).toHaveTextContent(
      /^🔧Dev$/,
    )
  })

  it("shows a workspace's metadata beside its name, as text", () => {
    render(
      <SessionSidebar
        sessions={[
          { ...SESSIONS[0], groupId: 'w1' },
          { ...SESSIONS[1], groupId: 'w2' },
        ]}
        groups={[
          { id: 'w1', name: 'api', meta: [{ key: 'pr', value: '<i>42</i>' }] },
          { id: 'w2', name: 'web' },
        ]}
        activeId={SESSIONS[0].id}
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
      />,
    )
    const chip = screen.getByText('pr: <i>42</i>')
    expect(chip.closest('[data-meta-chips]')).toHaveAttribute(
      'title',
      'Reported by a Herdr plugin\npr: <i>42</i>',
    )
    expect(document.querySelector('[data-meta-chips] i')).toBeNull()
  })

  it('shows the hidden characters of what runs in a session', () => {
    renderDesktop([{ ...SESSIONS[0], commands: ['vi\u202em'] }, SESSIONS[1]])
    expect(screen.getByText('vi⟨U+202E⟩m')).toBeInTheDocument()
  })

  it('shows the description in the session title', () => {
    renderDesktop()
    expect(screen.getByTitle('Shell - Terminal')).toBeInTheDocument()
  })

  it('shows the hidden characters of a session name', () => {
    renderDesktop([{ ...SESSIONS[0], name: 'Sh\u202eell' }, SESSIONS[1]])
    expect(screen.getByText('Sh⟨U+202E⟩ell')).toBeInTheDocument()
    expect(screen.getByTitle('Sh⟨U+202E⟩ell - Terminal')).toBeInTheDocument()
  })

  it('names the hover actions after the session', () => {
    renderDesktop()
    expect(screen.getByRole('button', { name: 'Edit Dev' })).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Remove Dev' }),
    ).toBeInTheDocument()
  })

  it('shows Add session button when form is hidden', () => {
    renderDesktop()
    expect(screen.getByTitle('Add new session')).toBeInTheDocument()
  })

  it('shows add form when Add button clicked', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    expect(screen.getByPlaceholderText('Session name')).toBeInTheDocument()
  })

  it('add form: input updates name', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    const input = screen.getByPlaceholderText('Session name')
    fireEvent.change(input, { target: { value: 'MySession' } })
    expect((input as HTMLInputElement).value).toBe('MySession')
  })

  it('add form: pressing Enter calls onAdd', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    const input = screen.getByPlaceholderText('Session name')
    fireEvent.change(input, { target: { value: 'NewSess' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onAdd).toHaveBeenCalledWith('NewSess', undefined)
  })

  it('add form: clicking Add button calls onAdd', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    fireEvent.change(screen.getByPlaceholderText('Session name'), {
      target: { value: 'NewSess' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    expect(onAdd).toHaveBeenCalledWith('NewSess', undefined)
  })

  it('add form: adds a session without a name, for it to be named', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    fireEvent.change(screen.getByPlaceholderText('Session name'), {
      target: { value: '   ' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    expect(onAdd).toHaveBeenCalledWith('', undefined)
  })

  it('add form: clicking Cancel hides the form', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(
      screen.queryByPlaceholderText('Session name'),
    ).not.toBeInTheDocument()
  })

  it('add form: icon picker changes icon', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    const iconPicker = screen.getAllByTestId('icon-picker')[0]
    fireEvent.click(iconPicker)
    // Icon changed to 🚀 — now add
    fireEvent.change(screen.getByPlaceholderText('Session name'), {
      target: { value: 'Rocket' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    expect(onAdd).toHaveBeenCalledWith('Rocket', '🚀')
  })

  it('add form: resets state after successful add', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    fireEvent.change(screen.getByPlaceholderText('Session name'), {
      target: { value: 'Temp' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    // Form should be hidden
    expect(
      screen.queryByPlaceholderText('Session name'),
    ).not.toBeInTheDocument()
  })

  it('edit form: starts edit via edit button hover action', () => {
    renderDesktop()
    // Find edit pencil button (hidden group-hover button)
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    expect(editBtns.length).toBeGreaterThan(0)
    fireEvent.click(editBtns[0])
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument()
  })

  it('edit form: double-click on session starts edit', () => {
    renderDesktop()
    const sessionBtns = screen
      .getAllByRole('button')
      .filter((b) => b.textContent?.includes('Shell') && b.closest('aside'))
    // Double click the session button
    const sessionBtn = sessionBtns.find((b) => b.className.includes('flex-1'))
    if (sessionBtn) {
      fireEvent.doubleClick(sessionBtn)
      expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument()
    }
  })

  it('edit form: updates name input', () => {
    renderDesktop()
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const input = screen.getByDisplayValue('Shell')
    fireEvent.change(input, { target: { value: 'Renamed' } })
    expect((input as HTMLInputElement).value).toBe('Renamed')
  })

  it('edit form: Save calls onUpdate', () => {
    renderDesktop()
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const input = screen.getByDisplayValue('Shell')
    fireEvent.change(input, { target: { value: 'Renamed' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'Renamed' })
  })

  it('edit form: a backend without tab renaming keeps the name', () => {
    renderDesktop(SESSIONS, { renameTab: false })
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const input = screen.getByDisplayValue('Shell') as HTMLInputElement
    expect(input.readOnly).toBe(true)
    expect(input).toHaveAccessibleDescription(
      'Open herdr-app once to rename this tab; only its icon changes here.',
    )
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'Shell' })
  })

  it("edit form: a terminal without herdr's labels keeps its own name, renamable", () => {
    renderDesktop([{ ...SESSIONS[0], unlabeled: true }, SESSIONS[1]], {
      renameTab: false,
    })
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const input = screen.getByDisplayValue('Shell') as HTMLInputElement
    expect(input.readOnly).toBe(false)
    fireEvent.change(input, { target: { value: 'Helper' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'Helper' })
  })

  it('edit form: Save does nothing if name is empty', () => {
    renderDesktop()
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const input = screen.getByDisplayValue('Shell')
    fireEvent.change(input, { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).not.toHaveBeenCalled()
  })

  it('edit form: Save does nothing if onUpdate not provided', () => {
    renderDesktop(SESSIONS, { onUpdate: undefined })
    // With no onUpdate, double-click does nothing (no edit buttons visible without onUpdate)
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    expect(editBtns.length).toBe(0)
  })

  it('edit form: Cancel hides edit form', () => {
    renderDesktop()
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(
      screen.queryByRole('button', { name: 'Save' }),
    ).not.toBeInTheDocument()
  })

  it('edit form: icon picker changes icon', () => {
    renderDesktop()
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const iconPickers = screen.getAllByTestId('icon-picker')
    fireEvent.click(iconPickers[0]) // changes to 🚀
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'Shell', icon: '🚀' })
  })

  it('edit form: Automatic gives the session back its automatic icon', () => {
    renderDesktop()
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const picker = () => screen.getAllByTestId('icon-picker')[0]
    // No icon picked yet: automatic, the default shown
    expect(picker()).toHaveAttribute('data-auto', 'true')
    expect(picker()).toHaveTextContent('📺')
    fireEvent.click(picker())
    expect(picker()).toHaveAttribute('data-auto', 'false')
    expect(picker()).toHaveTextContent('🚀')
    fireEvent.click(screen.getAllByTestId('icon-auto')[0])
    expect(picker()).toHaveAttribute('data-auto', 'true')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', {
      name: 'Shell',
      customIcon: false,
    })
  })

  it('edit form: a picked icon shows as it is, not automatic', () => {
    renderDesktop([
      { id: '1', name: 'Shell', icon: '🔨', customIcon: true, description: '' },
      { id: '2', name: 'Logs', icon: '📜', description: '' },
    ])
    const editBtns = document.querySelectorAll('button[title="Edit session"]')
    fireEvent.click(editBtns[0])
    const picker = screen.getAllByTestId('icon-picker')[0]
    expect(picker).toHaveAttribute('data-auto', 'false')
    expect(picker).toHaveTextContent('🔨')
  })

  it('add form: an icon picked, then Automatic, adds none', () => {
    renderDesktop()
    fireEvent.click(screen.getByTitle('Add new session'))
    fireEvent.click(screen.getAllByTestId('icon-picker')[0])
    fireEvent.click(screen.getAllByTestId('icon-auto')[0])
    fireEvent.change(screen.getByPlaceholderText('Session name'), {
      target: { value: 'Plain' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    expect(onAdd).toHaveBeenCalledWith('Plain', undefined)
  })

  it('remove button shown when sessions.length > 1', () => {
    renderDesktop()
    const removeBtns = document.querySelectorAll(
      'button[title="Remove session"]',
    )
    expect(removeBtns.length).toBeGreaterThan(0)
  })

  it('remove button hidden when only one session', () => {
    renderDesktop(SINGLE_SESSION)
    const removeBtns = document.querySelectorAll(
      'button[title="Remove session"]',
    )
    expect(removeBtns.length).toBe(0)
  })

  it('calls onRemove when remove button clicked', () => {
    renderDesktop()
    const removeBtns = document.querySelectorAll(
      'button[title="Remove session"]',
    )
    fireEvent.click(removeBtns[0])
    expect(onRemove).toHaveBeenCalledWith('1')
  })
})

describe('SessionSidebar — text size', () => {
  afterEach(() => localStorage.removeItem('termote-settings'))
  const props = {
    activeId: '1',
    onSelect: vi.fn(),
    onAdd: vi.fn(),
    onRemove: vi.fn(),
    onUpdate: vi.fn(),
  }

  it('zooms what is under the title bar, the title bar kept', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarScale: 85 }),
    )
    const { container } = render(
      <SessionSidebar sessions={SESSIONS} {...props} />,
    )
    const body = container.querySelector('[data-sidebar-body]') as HTMLElement
    expect(body.style.zoom).toBe('0.85')
    expect(body.textContent).toContain(SESSIONS[0].name)
    expect(body.querySelector('[data-titlebar]')).toBeNull()
  })

  it('leaves the sidebar as it was at the default 100%', () => {
    const { container } = render(
      <SessionSidebar sessions={SESSIONS} {...props} />,
    )
    // No wrapper, no zoom: the elements upstream draws
    expect(container.querySelector('[data-sidebar-body]')).toBeNull()
    expect(
      [...container.querySelectorAll<HTMLElement>('*')].some(
        (e) => e.style.zoom !== '',
      ),
    ).toBe(false)
  })

  it("zooms a phone sheet's list too, its header kept", () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarScale: 85 }),
    )
    render(<SessionSidebar sessions={SESSIONS} {...props} isMobile isOpen />)
    const body = document.querySelector('[data-sidebar-body]') as HTMLElement
    expect(body.style.zoom).toBe('0.85')
    expect(body.textContent).toContain(SESSIONS[0].name)
    expect(
      within(body).queryByRole('button', { name: 'Close sessions' }),
    ).toBeNull()
  })

  it('leaves a phone sheet as it was at the default 100%', () => {
    render(<SessionSidebar sessions={SESSIONS} {...props} isMobile isOpen />)
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(document.querySelector('[data-sidebar-body]')).toBeNull()
  })
})

describe('SessionSidebar — desktop on a touch screen', () => {
  const matchMedia = window.matchMedia
  afterEach(() => {
    window.matchMedia = matchMedia
  })

  // An iPad: the desktop layout, but no hover to show a row's buttons
  function renderTouch() {
    window.matchMedia = ((query: string) => ({
      ...matchMedia(query),
      matches: query === '(pointer: coarse)',
    })) as typeof matchMedia
    const props = {
      onSelect: vi.fn(),
      onRemove: vi.fn(),
      onUpdate: vi.fn(),
    }
    render(<SessionSidebar sessions={SESSIONS} activeId="1" {...props} />)
    return props
  }

  it('slides its own row, which still selects on a click', () => {
    const { onSelect } = renderTouch()
    const slid = screen.getByTestId('swipeable-2')
    expect(slid).toHaveAttribute('data-surface', 'bg-surface ui-terminal:bg-bg')
    const row = within(slid).getByText('Dev').closest('button')!
    fireEvent.click(row)
    expect(onSelect).toHaveBeenCalledWith('2')
    // Still draggable: the drag handlers sit round the slid row
    expect(slid.parentElement).toHaveClass('relative')
  })

  it('slides a row open to remove or rename it', () => {
    const { onRemove } = renderTouch()
    const slid = screen.getByTestId('swipeable-2')
    fireEvent.click(within(slid).getByText('Remove'))
    expect(onRemove).toHaveBeenCalledWith('2')
    fireEvent.click(within(slid).getByText('Edit'))
    expect(screen.getByDisplayValue('Dev')).toBeVisible()
  })
})

describe('SessionSidebar — desktop collapsed', () => {
  let onSelect: (...args: any[]) => any

  let onAdd: (...args: any[]) => any

  let onToggleCollapse: (...args: any[]) => any

  beforeEach(() => {
    onSelect = vi.fn()
    onAdd = vi.fn()
    onToggleCollapse = vi.fn()
  })

  function renderCollapsed(sessions = SESSIONS) {
    return render(
      <SessionSidebar
        sessions={sessions}
        activeId="1"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={vi.fn()}
        isCollapsed={true}
        onToggleCollapse={onToggleCollapse}
      />,
    )
  }

  it('shows the hidden characters of a session name in its title', () => {
    renderCollapsed([{ ...SESSIONS[0], name: 'Sh\u202eell' }, SESSIONS[1]])
    expect(screen.getByTitle('Sh⟨U+202E⟩ell')).toBeInTheDocument()
  })

  it('renders expand button in collapsed mode', () => {
    renderCollapsed()
    expect(
      screen.getByRole('button', { name: 'Expand sidebar' }),
    ).toBeInTheDocument()
  })

  it('keeps the rail below the status bar', () => {
    renderCollapsed()
    expect(screen.getByRole('complementary')).toHaveClass(
      'pt-[env(safe-area-inset-top)]',
      'ipad-window:pt-9',
    )
  })

  it('starts the rail below window controls drawn on the left', () => {
    renderCollapsed()
    const expand = screen.getByRole('button', { name: 'Expand sidebar' })
    expect(expand.parentElement).toHaveClass(
      'py-2',
      'wco:pt-[calc(0.5rem+var(--titlebar-left-height))]',
    )
  })

  it('calls onToggleCollapse when expand button clicked', () => {
    renderCollapsed()
    fireEvent.click(screen.getByRole('button', { name: 'Expand sidebar' }))
    expect(onToggleCollapse).toHaveBeenCalled()
  })

  it('renders session icons in collapsed mode', () => {
    renderCollapsed()
    expect(screen.getByText('💻')).toBeInTheDocument()
    expect(screen.getByText('🔧')).toBeInTheDocument()
  })

  it('calls onSelect when collapsed session icon clicked', () => {
    renderCollapsed()
    // session buttons — find by title
    const sessionBtn = screen.getByTitle('Shell')
    fireEvent.click(sessionBtn)
    expect(onSelect).toHaveBeenCalledWith('1')
  })

  it('applies active class to active session in collapsed mode', () => {
    renderCollapsed()
    const activeBtn = screen.getByTitle('Shell')
    expect(activeBtn).toHaveAttribute('aria-current', 'true')
    expect(activeBtn).toHaveClass('bg-accent-soft')
    expect(screen.getByTitle('Dev')).not.toHaveAttribute('aria-current')
  })

  it('collapsed add button expands sidebar and shows add form', () => {
    renderCollapsed()
    const addBtn = screen.getByTitle('Add new session')
    fireEvent.click(addBtn)
    expect(onToggleCollapse).toHaveBeenCalled()
  })

  it('calls onToggleCollapse with undefined gracefully', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="1"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={vi.fn()}
        isCollapsed={true}
        // No onToggleCollapse
      />,
    )
    // Should not throw
    fireEvent.click(screen.getByRole('button', { name: 'Expand sidebar' }))
  })

  it('anchors the agent badge to the session icon in a fixed-size circle', () => {
    renderCollapsed([{ ...SESSIONS[0], agentStatus: 'working' }])
    const circle = screen.getByRole('img', {
      name: 'Agent working',
    }).parentElement!
    expect(circle.className).toContain('size-3.5')
    expect(circle.className).toContain('absolute')
    const icon = circle.parentElement!
    expect(icon.className).toContain('leading-none')
    expect(icon).toHaveTextContent('💻')
  })
})

describe('SessionSidebar — mobile mode', () => {
  let onSelect: (...args: any[]) => any

  let onAdd: (...args: any[]) => any

  let onRemove: (...args: any[]) => any

  let onUpdate: (...args: any[]) => any

  let onClose: (...args: any[]) => any

  beforeEach(() => {
    onSelect = vi.fn()
    onAdd = vi.fn()
    onRemove = vi.fn()
    onUpdate = vi.fn()
    onClose = vi.fn()
  })

  function renderMobile(isOpen = true, sessions = SESSIONS) {
    return render(
      <SessionSidebar
        sessions={sessions}
        activeId="1"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={onRemove}
        onUpdate={onUpdate}
        isMobile={true}
        isOpen={isOpen}
        onClose={onClose}
      />,
    )
  }

  it('renders the list in a sheet titled Sessions', () => {
    renderMobile()
    expect(screen.getByRole('dialog', { name: 'Sessions' })).toBeInTheDocument()
    expect(document.querySelector('aside')).toBeNull()
  })

  it('renders nothing while closed', () => {
    renderMobile(false)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('calls onClose on a tap on the scrim', () => {
    renderMobile()
    const dialog = screen.getByRole('dialog')
    fireEvent.pointerDown(dialog)
    fireEvent.click(dialog)
    expect(onClose).toHaveBeenCalled()
  })

  it('calls onClose when the close button is clicked', () => {
    renderMobile()
    fireEvent.click(screen.getByRole('button', { name: 'Close sessions' }))
    expect(onClose).toHaveBeenCalled()
  })

  it('works without onClose', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="1"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={onRemove}
        isMobile
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Close sessions' }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('renders SwipeableSessionItem for each session', () => {
    renderMobile()
    expect(screen.getByTestId('swipeable-1')).toBeInTheDocument()
    expect(screen.getByTestId('swipeable-2')).toBeInTheDocument()
  })

  it('marks active session in swipeable item', () => {
    renderMobile()
    const item = screen.getByTestId('swipeable-1')
    expect(item.getAttribute('data-active')).toBe('true')
  })

  it('onSelect callback from SwipeableSessionItem calls parent onSelect', () => {
    renderMobile()
    const item = screen.getByTestId('swipeable-1')
    fireEvent.click(item.querySelector('button')!) // "Select"
    expect(onSelect).toHaveBeenCalledWith('1')
  })

  it('onEdit callback from SwipeableSessionItem starts edit form', () => {
    renderMobile()
    const item = screen.getByTestId('swipeable-1')
    const editBtn = Array.from(item.querySelectorAll('button')).find(
      (b) => b.textContent === 'Edit',
    )!
    fireEvent.click(editBtn)
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument()
  })

  it('onRemove callback from SwipeableSessionItem calls onRemove', () => {
    renderMobile()
    const item = screen.getByTestId('swipeable-1')
    const removeBtn = Array.from(item.querySelectorAll('button')).find(
      (b) => b.textContent === 'Remove',
    )!
    fireEvent.click(removeBtn)
    expect(onRemove).toHaveBeenCalledWith('1')
  })

  it('shows Add session button in mobile mode', () => {
    renderMobile()
    expect(screen.getByTitle('Add new session')).toBeInTheDocument()
  })

  it('add form works in mobile mode', () => {
    renderMobile()
    fireEvent.click(screen.getByTitle('Add new session'))
    // The header button gives way to the form at the top of the list
    expect(screen.queryByTitle('Add new session')).toBeNull()
    fireEvent.change(screen.getByPlaceholderText('Session name'), {
      target: { value: 'Mobile Session' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    expect(onAdd).toHaveBeenCalledWith('Mobile Session', undefined)
  })

  it('mobile edit form: Save calls onUpdate', () => {
    renderMobile()
    const item = screen.getByTestId('swipeable-1')
    const editBtn = Array.from(item.querySelectorAll('button')).find(
      (b) => b.textContent === 'Edit',
    )!
    fireEvent.click(editBtn)
    const input = screen.getByDisplayValue('Shell')
    fireEvent.change(input, { target: { value: 'Updated' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'Updated' })
  })

  // Opens the current session's menu and picks Edit
  const editCurrent = (current: HTMLElement) => {
    fireEvent.click(
      within(current).getByRole('button', { name: /^Actions for/ }),
    )
    fireEvent.click(screen.getByRole('menuitem', { name: 'Edit' }))
  }

  // The sheet's scroller spans 0-400 with the pinned current session over
  // 0-100; the active row sits at rowTop
  const openOnRow = (rowTop: number) => {
    const rect = Element.prototype.getBoundingClientRect
    Element.prototype.getBoundingClientRect = function (this: Element) {
      const [top, height] =
        this.getAttribute('data-testid') === 'swipeable-2'
          ? [rowTop, 40]
          : this.getAttribute('data-testid') === 'sheet-pinned'
            ? [0, 100]
            : [0, 400]
      return { top, height, bottom: top + height } as DOMRect
    }
    try {
      const { rerender } = renderMobile(false)
      rerender(
        <SessionSidebar
          sessions={SESSIONS}
          activeId="2"
          onSelect={onSelect}
          onAdd={onAdd}
          onRemove={onRemove}
          isMobile
          isOpen
        />,
      )
    } finally {
      Element.prototype.getBoundingClientRect = rect
    }
    // The sheet's scroller, whatever wraps the list inside it
    return screen
      .getByTestId('swipeable-2')
      .closest('.overflow-y-auto') as HTMLElement
  }

  it('centres a hidden active session below the current one, scrolling nothing else', () => {
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    // Row centre 720, visible area 100-400 centred on 250
    expect(openOnRow(700).scrollTop).toBe(470)
    expect(scroll).not.toHaveBeenCalled()
  })

  it('scrolls the sheet, not the zoom wrapper, at another sidebar text size', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ sidebarScale: 85 }),
    )
    try {
      const scroller = openOnRow(700)
      const wrapper = document.querySelector(
        '[data-sidebar-body]',
      ) as HTMLElement
      // The list sits in the wrapper, the wrapper in the scroller
      expect(wrapper.parentElement).toBe(scroller)
      expect(scroller.scrollTop).toBe(470)
      expect(wrapper.scrollTop).toBe(0)
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  it('keeps the list at its top when the active session is in sight', () => {
    expect(openOnRow(300).scrollTop).toBe(0)
  })

  it('scrolls to an active session hidden under the current one', () => {
    const scroller = openOnRow(60)
    // Row centre 80 → moves up by 170 (a browser clamps it at 0; jsdom does not)
    expect(scroller.scrollTop).toBe(-170)
  })

  it('shows the hidden characters of the current session name', () => {
    renderMobile(true, [{ ...SESSIONS[0], name: 'Sh\u202eell' }, SESSIONS[1]])
    const current = screen.getByRole('region', { name: 'Current session' })
    expect(current).toHaveTextContent('Sh⟨U+202E⟩ell')
  })

  it('shows the current session on one line with Edit and Delete in its menu', () => {
    renderMobile()
    const current = screen.getByRole('region', { name: 'Current session' })
    expect(current).toHaveTextContent('💻')
    expect(current).toHaveTextContent('Shell')
    fireEvent.click(
      within(current).getByRole('button', { name: 'Actions for Shell' }),
    )
    fireEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))
    expect(onRemove).toHaveBeenCalledWith('1')
  })

  it('pins the agent filter under the current session', () => {
    render(
      <SessionSidebar
        sessions={[{ ...SESSIONS[0], hasAgent: true }, SESSIONS[1]]}
        activeId="1"
        onSelect={onSelect}
        onFilterChange={vi.fn()}
        isMobile
        isOpen
      />,
    )
    const pinned = screen.getByTestId('sheet-pinned')
    expect(pinned).toHaveClass('sticky')
    expect(
      within(pinned).getByRole('region', { name: 'Current session' }),
    ).toBeInTheDocument()
    expect(
      within(pinned).getByRole('radiogroup', { name: 'Filter sessions' }),
    ).toBeInTheDocument()
  })

  it('edits the current session in its row, not in the list', () => {
    renderMobile()
    const current = screen.getByRole('region', { name: 'Current session' })
    editCurrent(current)
    // One form, in the row; the list keeps the session's item.
    expect(within(current).getByDisplayValue('Shell')).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Save' })).toHaveLength(1)
    expect(screen.getByTestId('swipeable-1')).toBeInTheDocument()
    fireEvent.change(screen.getByDisplayValue('Shell'), {
      target: { value: 'Renamed' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'Renamed' })
    expect(
      within(current).getByRole('button', { name: 'Actions for Shell' }),
    ).toBeInTheDocument()
  })

  it('drops an open edit when the sheet closes', () => {
    const { rerender } = renderMobile()
    editCurrent(screen.getByRole('region', { name: 'Current session' }))
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument()
    const props = {
      sessions: SESSIONS,
      activeId: '1',
      onSelect,
      onAdd,
      onRemove,
      onUpdate,
      isMobile: true,
    }
    rerender(<SessionSidebar {...props} isOpen={false} />)
    rerender(<SessionSidebar {...props} isOpen />)
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
  })

  it('keeps its forms clear of the pinned current session and filter', () => {
    renderMobile()
    fireEvent.click(screen.getByTitle('Add new session'))
    expect(
      screen.getByPlaceholderText('Session name').closest('.scroll-mt-28'),
    ).toBeInTheDocument()
  })

  it('has no actions menu with one session and without onUpdate', () => {
    render(
      <SessionSidebar
        sessions={SINGLE_SESSION}
        activeId="1"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={onRemove}
        isMobile
      />,
    )
    const current = screen.getByRole('region', { name: 'Current session' })
    expect(within(current).queryByRole('button')).toBeNull()
  })

  it('has no current session row when the active id is unknown', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        activeId="missing"
        onSelect={onSelect}
        onAdd={onAdd}
        onRemove={onRemove}
        isMobile
      />,
    )
    expect(screen.queryByRole('region', { name: 'Current session' })).toBeNull()
  })
})

describe('SessionSidebar — groups', () => {
  const GROUPS: SessionGroup[] = [
    { id: 'w1', name: 'api', agentStatus: 'blocked' },
    { id: 'w2', name: '' },
  ]
  const TABS: Session[] = [
    {
      id: 'w1:t1',
      name: 'agents',
      icon: '📺',
      description: '',
      groupId: 'w1',
      agentStatus: 'blocked',
    },
    { id: 'w1:t2', name: 'shell', icon: '📺', description: '', groupId: 'w1' },
    { id: 'w2:t1', name: 'dev', icon: '📺', description: '', groupId: 'w2' },
  ]

  beforeEach(() => localStorage.clear())

  function renderGroups(overrides = {}) {
    return render(
      <SessionSidebar
        sessions={TABS}
        groups={GROUPS}
        activeId="w1:t1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        onUpdate={vi.fn()}
        {...overrides}
      />,
    )
  }

  it('shows the hidden characters of a group name', () => {
    renderGroups({ groups: [{ ...GROUPS[0], name: 'a\u202epi' }, GROUPS[1]] })
    expect(
      screen.getByRole('region', { name: 'a⟨U+202E⟩pi' }),
    ).toBeInTheDocument()
    expect(screen.getByText('a⟨U+202E⟩pi')).toBeInTheDocument()
  })

  it('hides the header for a single group', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        groups={[{ id: 'main', name: 'main' }]}
        activeId="1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
      />,
    )
    expect(screen.queryByRole('region')).toBeNull()
    expect(screen.queryByText('main')).toBeNull()
    expect(screen.getByText('Shell')).toBeInTheDocument()
    // No header to line up with: the flat list is not indented
    expect(document.querySelector('.pl-4\\.5')).toBeNull()
  })

  it('lists tabs under a header per group, with counts and badges', () => {
    renderGroups()
    const api = screen.getByRole('region', { name: 'api' })
    expect(api).toHaveTextContent('agents')
    expect(api).toHaveTextContent('shell')
    expect(api).not.toHaveTextContent('dev')
    expect(
      screen.getByRole('button', { name: /api.*2/, expanded: true }),
    ).toBeInTheDocument()
    // Group badge and tab badge
    expect(screen.getAllByRole('img', { name: 'Agent blocked' })).toHaveLength(
      2,
    )
    // A group without a name falls back to its id
    expect(screen.getByRole('region', { name: 'w2' })).toHaveTextContent('dev')
  })

  it('collapses one group and remembers it', () => {
    renderGroups()
    fireEvent.click(screen.getByRole('button', { name: /api/ }))
    expect(screen.queryByText('agents')).toBeNull()
    expect(screen.getByText('dev')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: /api/, expanded: false }),
    ).toBeInTheDocument()
    expect(
      JSON.parse(localStorage.getItem('termote-group-collapsed')!),
    ).toEqual({ w1: true })
  })

  it('groups swipeable items on mobile', () => {
    renderGroups({ isMobile: true })
    const web = screen.getByRole('region', { name: 'w2' })
    expect(web).toContainElement(screen.getByTestId('swipeable-w2:t1'))
  })

  it('sets each workspace apart with a bold header and a line above', () => {
    renderGroups()
    const api = screen.getByRole('region', { name: 'api' })
    const w2 = screen.getByRole('region', { name: 'w2' })
    // first: drops the line above the first group shown; the groups have a
    // parent of their own so nothing else can be that first child
    expect(api.parentElement).toBe(w2.parentElement)
    expect(api.parentElement?.firstElementChild).toBe(api)
    expect(w2).toHaveClass('border-t', 'first:border-t-0')
    const header = screen.getByRole('button', { name: /api.*2/ })
    expect(header).toHaveClass('text-fg', 'font-semibold')
    expect(header).not.toHaveClass('text-fg-subtle')
    // The count stays lighter than the name
    expect(within(header).getByText('2')).toHaveClass('text-fg-muted')
  })

  it('indents the desktop rows under their header, not a phone’s', () => {
    const { unmount } = renderGroups()
    const rows = (name: string) =>
      screen.getByRole('region', { name }).querySelector('.pl-4\\.5')
    expect(rows('api')).toContainElement(screen.getByText('agents'))
    unmount()
    renderGroups({ isMobile: true })
    expect(rows('api')).toBeNull()
    // The phone's sheet puts buttons above the list: still a parent of
    // their own for the groups
    const api = screen.getByRole('region', { name: 'api' })
    expect(api.parentElement?.firstElementChild).toBe(api)
  })

  it('shows tab badges in the icon-only sidebar', () => {
    renderGroups({ isCollapsed: true })
    expect(screen.getByRole('img', { name: 'Agent blocked' })).toBeVisible()
  })

  it('names each group above its icons in the icon-only sidebar', () => {
    renderGroups({ isCollapsed: true })
    const api = screen.getByRole('region', { name: 'api' })
    expect(within(api).getByTitle('api')).toHaveTextContent('api')
    expect(within(api).getByTitle('agents')).toBeInTheDocument()
    expect(within(api).getByTitle('shell')).toBeInTheDocument()
    expect(within(api).queryByTitle('dev')).toBeNull()
    // A group without a name falls back to its id
    const w2 = screen.getByRole('region', { name: 'w2' })
    expect(within(w2).getByTitle('w2')).toBeInTheDocument()
    expect(within(w2).getByTitle('dev')).toBeInTheDocument()
  })

  it('puts a worktree’s branch in its name’s tooltip in the icon-only sidebar', () => {
    renderGroups({
      isCollapsed: true,
      groups: [
        GROUPS[0],
        {
          ...GROUPS[1],
          name: 'fix',
          worktree: { linked: true, parent: 'w1', branch: 'b' },
        },
      ],
    })
    const fix = screen.getByRole('region', { name: 'fix' })
    expect(within(fix).getByText('fix')).toHaveAttribute('title', 'fix\nb')
  })

  it('leaves a group with no match out of the icon-only sidebar', () => {
    renderGroups({
      sessions: [{ ...TABS[0], hasAgent: true }, ...TABS.slice(1)],
      isCollapsed: true,
      onFilterChange: vi.fn(),
      filter: 'needs-you',
    })
    expect(screen.getByRole('region', { name: 'api' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'w2' })).toBeNull()
  })

  it('keeps a single group’s icon-only sidebar flat', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS}
        groups={[{ id: 'main', name: 'main' }]}
        activeId="1"
        onSelect={vi.fn()}
        isCollapsed
      />,
    )
    expect(screen.queryByRole('region')).toBeNull()
    expect(screen.queryByText('main')).toBeNull()
  })
})

describe('SessionSidebar — filter bar', () => {
  const SESSIONS_WITH_AGENTS: Session[] = [
    {
      id: '1',
      name: 'Blocked',
      icon: '🔴',
      description: '',
      panes: [
        { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'blocked' },
      ],
    },
    {
      id: '2',
      name: 'Working',
      icon: '🟡',
      description: '',
      panes: [
        { id: 'p2', label: 'p2', hasAgent: true, agentStatus: 'working' },
      ],
    },
    {
      id: '3',
      name: 'No agent',
      icon: '💻',
      description: '',
      hasAgent: false,
    },
  ]

  function renderWithFilter(sessions = SESSIONS_WITH_AGENTS, overrides = {}) {
    const onFilterChange = vi.fn()
    const onSelect = vi.fn()
    const onAdd = vi.fn()
    const onRemove = vi.fn()
    const onToggleCollapse = vi.fn()
    return {
      ...render(
        <SessionSidebar
          sessions={sessions}
          activeId="1"
          onSelect={onSelect}
          onAdd={onAdd}
          onRemove={onRemove}
          onToggleCollapse={onToggleCollapse}
          onFilterChange={onFilterChange}
          filter="all"
          {...overrides}
        />,
      ),
      onFilterChange,
    }
  }

  it('hides filter bar when onFilterChange not provided', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS_WITH_AGENTS}
        activeId="1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        onToggleCollapse={vi.fn()}
      />,
    )
    expect(
      screen.queryByRole('radiogroup', { name: 'Filter sessions' }),
    ).not.toBeInTheDocument()
  })

  it('hides filter bar when no session has an agent', () => {
    const noAgentSessions: Session[] = [
      { id: '1', name: 'S1', icon: '💻', description: '', hasAgent: false },
      { id: '2', name: 'S2', icon: '💻', description: '', hasAgent: false },
    ]
    renderWithFilter(noAgentSessions)
    expect(
      screen.queryByRole('radiogroup', { name: 'Filter sessions' }),
    ).not.toBeInTheDocument()
  })

  it('shows filter bar when onFilterChange provided and some session has agent', () => {
    renderWithFilter()
    expect(
      screen.getByRole('radiogroup', { name: 'Filter sessions' }),
    ).toBeInTheDocument()
  })

  it('displays all four filter options', () => {
    renderWithFilter()
    expect(
      screen.getByRole('radio', { name: 'All sessions' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Needs you/ })).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Working/ })).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Agents/ })).toBeInTheDocument()
  })

  it('calls onFilterChange when filter radio clicked', () => {
    const { onFilterChange } = renderWithFilter()
    const needsYouBtn = screen.getByRole('radio', { name: /Needs you/ })
    fireEvent.click(needsYouBtn)
    expect(onFilterChange).toHaveBeenCalledWith('needs-you')
  })

  it('shows only matching sessions when filter is applied', () => {
    renderWithFilter(SESSIONS_WITH_AGENTS, { filter: 'needs-you' })
    expect(screen.getByText('Blocked')).toBeInTheDocument()
    // When a session is not matching, it should not be visible in the main list
  })

  it('shows empty state when no sessions match the filter', () => {
    const onlyBlocked: Session[] = [
      {
        id: '1',
        name: 'Blocked',
        icon: '🔴',
        description: '',
        panes: [
          { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'blocked' },
        ],
      },
    ]
    renderWithFilter(onlyBlocked, { filter: 'working' })
    expect(screen.getByText('No sessions match')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Show all' })).toBeInTheDocument()
  })

  it('calls onFilterChange with "all" when Show all button clicked', () => {
    const onlyBlocked: Session[] = [
      {
        id: '1',
        name: 'Blocked',
        icon: '🔴',
        description: '',
        panes: [
          { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'blocked' },
        ],
      },
    ]
    const { onFilterChange } = renderWithFilter(onlyBlocked, {
      filter: 'working',
    })
    const showAllBtn = screen.getByRole('button', { name: 'Show all' })
    fireEvent.click(showAllBtn)
    expect(onFilterChange).toHaveBeenCalledWith('all')
  })

  it('applies sortBlockedFirst when enabled', () => {
    const sessions: Session[] = [
      {
        id: '3',
        name: 'Working',
        icon: '🟡',
        description: '',
        panes: [
          { id: 'p3', label: 'p3', hasAgent: true, agentStatus: 'working' },
        ],
      },
      {
        id: '1',
        name: 'Blocked',
        icon: '🔴',
        description: '',
        panes: [
          { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'blocked' },
        ],
      },
      {
        id: '2',
        name: 'Idle',
        icon: '⚪',
        description: '',
        hasAgent: false,
      },
    ]
    renderWithFilter(sessions, { sortBlockedFirst: true })
    const items = screen.getAllByText(/^(Blocked|Working|Idle)$/)
    expect(items[0]).toHaveTextContent('Blocked')
    expect(items[1]).toHaveTextContent('Working')
    expect(items[2]).toHaveTextContent('Idle')
  })

  it('hides group without matches when filtering', () => {
    const GROUPED_SESSIONS: Session[] = [
      {
        id: '1',
        name: 'Blocked in web',
        icon: '🔴',
        description: '',
        groupId: 'web',
        panes: [
          { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'blocked' },
        ],
      },
      {
        id: '2',
        name: 'Working in app',
        icon: '🟡',
        description: '',
        groupId: 'app',
        panes: [
          { id: 'p2', label: 'p2', hasAgent: true, agentStatus: 'working' },
        ],
      },
    ]
    const GROUPS = [
      { id: 'web', name: 'Web' },
      { id: 'app', name: 'App' },
    ]
    renderWithFilter(GROUPED_SESSIONS, {
      groups: GROUPS,
      filter: 'needs-you',
    })
    // When filtering for 'needs-you' (blocked), only 'web' group with matching session shows
    expect(screen.getByRole('region', { name: 'Web' })).toBeInTheDocument()
    expect(
      screen.queryByRole('region', { name: 'App' }),
    ).not.toBeInTheDocument()
  })

  it('draws no line above the first group a filter leaves', () => {
    renderWithFilter(
      [
        {
          id: '2',
          name: 'Working in app',
          icon: '🟡',
          description: '',
          groupId: 'app',
          panes: [
            { id: 'p2', label: 'p2', hasAgent: true, agentStatus: 'working' },
          ],
        },
        {
          id: '1',
          name: 'Blocked in web',
          icon: '🔴',
          description: '',
          groupId: 'web',
          panes: [
            { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'blocked' },
          ],
        },
      ],
      {
        groups: [
          { id: 'app', name: 'App' },
          { id: 'web', name: 'Web' },
        ],
        filter: 'needs-you',
      },
    )
    // The hidden first group leaves no element behind: first: (no line)
    // lands on the first group still shown
    const web = screen.getByRole('region', { name: 'Web' })
    expect(web.parentElement?.firstElementChild).toBe(web)
    expect(web).toHaveClass('first:border-t-0')
  })
  const pane = (id: string, agentStatus: 'blocked' | 'working') => ({
    id,
    label: id,
    hasAgent: true,
    agentStatus,
  })
  const TWO_GROUPS = [
    { id: 'web', name: 'Web' },
    { id: 'app', name: 'App' },
  ]
  const GROUPED: Session[] = [
    {
      id: 'w1',
      name: 'Web working',
      icon: '🟡',
      description: '',
      groupId: 'web',
      panes: [pane('a', 'working')],
    },
    {
      id: 'w2',
      name: 'Web blocked',
      icon: '🔴',
      description: '',
      groupId: 'web',
      panes: [pane('b', 'blocked')],
    },
    {
      id: 'a1',
      name: 'App working',
      icon: '🟢',
      description: '',
      groupId: 'app',
      panes: [pane('c', 'working')],
    },
    {
      id: 'a2',
      name: 'App blocked',
      icon: '🟠',
      description: '',
      groupId: 'app',
      panes: [pane('d', 'blocked')],
    },
  ]

  it('holds a matching group open while filtering and leaves its saved state alone', () => {
    localStorage.setItem(
      'termote-group-collapsed',
      JSON.stringify({ web: true }),
    )
    const { rerender } = renderWithFilter(GROUPED, {
      groups: TWO_GROUPS,
      filter: 'needs-you',
    })
    const header = screen
      .getByRole('region', { name: 'Web' })
      .querySelector('button[aria-expanded]')!
    expect(header).toBeDisabled()
    expect(header).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByText('Web blocked')).toBeInTheDocument()
    fireEvent.click(header)
    expect(
      JSON.parse(localStorage.getItem('termote-group-collapsed')!),
    ).toEqual({ web: true })

    rerender(
      <SessionSidebar
        sessions={GROUPED}
        groups={TWO_GROUPS}
        activeId="w1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        onFilterChange={vi.fn()}
        filter="all"
      />,
    )
    expect(
      screen
        .getByRole('region', { name: 'Web' })
        .querySelector('button[aria-expanded]'),
    ).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByText('Web blocked')).not.toBeInTheDocument()
    localStorage.removeItem('termote-group-collapsed')
  })

  it('clears the filter when a session is added so the new one shows', () => {
    const onAdd = vi.fn()
    const { onFilterChange } = renderWithFilter(SESSIONS_WITH_AGENTS, {
      filter: 'needs-you',
      onAdd,
    })
    fireEvent.click(screen.getByRole('button', { name: /New session/ }))
    const input = screen.getByPlaceholderText('Session name')
    fireEvent.change(input, { target: { value: 'Fresh' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onFilterChange).toHaveBeenCalledWith('all')
    expect(onAdd).toHaveBeenCalledWith('Fresh', undefined)
  })

  it('does not touch the filter when adding without one', () => {
    const { onFilterChange } = renderWithFilter(SESSIONS_WITH_AGENTS)
    fireEvent.click(screen.getByRole('button', { name: /New session/ }))
    const input = screen.getByPlaceholderText('Session name')
    fireEvent.change(input, { target: { value: 'Fresh' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onFilterChange).not.toHaveBeenCalled()
  })

  it('keeps the row being edited when it stops matching', () => {
    const working: Session[] = [
      {
        id: '1',
        name: 'Agent',
        icon: '🟡',
        description: '',
        panes: [pane('p', 'working')],
      },
      {
        id: '2',
        name: 'Other',
        icon: '🔴',
        description: '',
        panes: [pane('q', 'blocked')],
      },
    ]
    const props = {
      groups: [],
      activeId: '1',
      onSelect: vi.fn(),
      onAdd: vi.fn(),
      onRemove: vi.fn(),
      onUpdate: vi.fn(),
      onFilterChange: vi.fn(),
      filter: 'working' as const,
    }
    const { rerender } = render(
      <SessionSidebar sessions={working} {...props} />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Edit Agent' }))
    const done: Session[] = [
      {
        ...working[0],
        panes: [{ id: 'p', label: 'p', hasAgent: true, agentStatus: 'done' }],
      },
      working[1],
    ]
    rerender(<SessionSidebar sessions={done} {...props} />)
    expect(screen.getByRole('textbox', { name: 'Session name' })).toHaveValue(
      'Agent',
    )
  })

  it('ignores a filter given without onFilterChange', () => {
    render(
      <SessionSidebar
        sessions={SESSIONS_WITH_AGENTS}
        activeId="1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        filter="needs-you"
      />,
    )
    expect(screen.getByText('Working')).toBeInTheDocument()
    expect(screen.getByText('No agent')).toBeInTheDocument()
  })

  it('filters the collapsed rail and marks the expand button', () => {
    renderWithFilter(SESSIONS_WITH_AGENTS, {
      isCollapsed: true,
      filter: 'needs-you',
    })
    expect(
      screen.getByRole('button', { name: 'Expand sidebar, filtered' }),
    ).toBeInTheDocument()
    expect(screen.getByTitle('Blocked')).toBeInTheDocument()
    expect(screen.queryByTitle('Working')).not.toBeInTheDocument()
  })

  it('sorts the collapsed rail blocked first within each group', () => {
    renderWithFilter(GROUPED, {
      groups: TWO_GROUPS,
      isCollapsed: true,
      sortBlockedFirst: true,
    })
    expect(
      screen.getByRole('button', { name: 'Expand sidebar' }),
    ).toBeInTheDocument()
    const titles = screen
      .getAllByRole('button')
      .map((b) => b.getAttribute('title'))
      .filter((t) => t?.startsWith('Web ') || t?.startsWith('App '))
    expect(titles).toEqual([
      'Web blocked',
      'Web working',
      'App blocked',
      'App working',
    ])
  })
})

describe('SessionSidebar — group actions', () => {
  const MAIN: Session = {
    id: '0',
    name: 'shell',
    icon: '💻',
    description: '',
    groupId: 'main',
  }
  const WORK: Session = {
    id: '$3:0',
    name: 'build',
    icon: '💻',
    description: '',
    groupId: '$3',
  }
  const actions = (over = {}) => ({
    kind: 'tmux' as const,
    onNew: vi.fn(),
    onRename: vi.fn(async () => {}),
    onClose: vi.fn(),
    canRename: (id: string) => id.startsWith('$'),
    ...over,
  })

  beforeEach(() => localStorage.clear())

  const renderWith = (groupActions?: ReturnType<typeof actions>, props = {}) =>
    render(
      <SessionSidebar
        sessions={[MAIN, WORK]}
        groups={[
          { id: 'main', name: 'main' },
          { id: '$3', name: 'work' },
        ]}
        activeId="0"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        groupActions={groupActions}
        {...props}
      />,
    )

  const openMenu = (name: string) =>
    fireEvent.click(
      screen.getByRole('button', { name: `Actions for tmux session ${name}` }),
    )

  it('offers nothing without caps.groups', () => {
    renderWith(undefined)
    expect(screen.queryByText('New tmux session')).toBeNull()
    expect(screen.queryByRole('button', { name: /actions:/ })).toBeNull()
  })

  it('shows the header of a single group so its menu has a place', () => {
    render(
      <SessionSidebar
        sessions={[MAIN]}
        groups={[{ id: 'main', name: 'main' }]}
        activeId="0"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        groupActions={actions()}
      />,
    )
    expect(screen.getByRole('region', { name: 'main' })).toBeInTheDocument()
  })

  it('opens the New dialog, clearing a filter first', () => {
    const a = actions()
    const onFilterChange = vi.fn()
    renderWith(a, {
      filter: 'agents',
      onFilterChange,
      sessions: [{ ...MAIN, hasAgent: true }, WORK],
    })
    fireEvent.click(screen.getByRole('button', { name: 'New tmux session' }))
    expect(a.onNew).toHaveBeenCalled()
    expect(onFilterChange).toHaveBeenCalledWith('all')
  })

  it('the default session has Close and no Rename', () => {
    const a = actions()
    renderWith(a)
    openMenu('main')
    expect(screen.queryByRole('menuitem', { name: 'Rename' })).toBeNull()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Close' }))
    expect(a.onClose).toHaveBeenCalledWith('main')
  })

  it('renames a group in place', async () => {
    const a = actions()
    renderWith(a)
    openMenu('work')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
    const input = screen.getByRole('textbox', {
      name: 'New name for tmux session work',
    })
    fireEvent.change(input, { target: { value: ' web ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await vi.waitFor(() => expect(a.onRename).toHaveBeenCalledWith('$3', 'web'))
    await vi.waitFor(() =>
      expect(
        screen.queryByRole('textbox', {
          name: 'New name for tmux session work',
        }),
      ).toBeNull(),
    )
  })

  it('an unchanged or empty name just closes the field; Escape and Cancel too', () => {
    const a = actions()
    renderWith(a)
    for (const close of [
      () => fireEvent.click(screen.getByRole('button', { name: 'Save' })),
      () =>
        fireEvent.keyDown(
          screen.getByRole('textbox', {
            name: 'New name for tmux session work',
          }),
          {
            key: 'Escape',
          },
        ),
      () => fireEvent.click(screen.getByRole('button', { name: 'Cancel' })),
    ]) {
      openMenu('work')
      fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
      close()
      expect(
        screen.queryByRole('textbox', {
          name: 'New name for tmux session work',
        }),
      ).toBeNull()
    }
    openMenu('work')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
    fireEvent.change(
      screen.getByRole('textbox', { name: 'New name for tmux session work' }),
      {
        target: { value: '  ' },
      },
    )
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(a.onRename).not.toHaveBeenCalled()
  })

  it('a name over 64 bytes is refused before sending', () => {
    const a = actions()
    renderWith(a)
    openMenu('work')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
    const input = screen.getByRole('textbox', {
      name: 'New name for tmux session work',
    })
    fireEvent.change(input, { target: { value: 'é'.repeat(33) } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Use at most 64 bytes')
    expect(input).toHaveAccessibleDescription('Use at most 64 bytes')
    expect(a.onRename).not.toHaveBeenCalled()
  })

  it('a second Enter while saving sends nothing more', async () => {
    let resolve!: () => void
    const a = actions({
      onRename: vi.fn(() => new Promise<void>((r) => (resolve = r))),
    })
    renderWith(a)
    openMenu('work')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
    const input = screen.getByRole('textbox', {
      name: 'New name for tmux session work',
    })
    fireEvent.change(input, { target: { value: 'web' } })
    fireEvent.submit(input.closest('form')!)
    fireEvent.submit(input.closest('form')!)
    expect(a.onRename).toHaveBeenCalledTimes(1)
    await act(async () => resolve())
  })

  it('says why a rename was refused and keeps the field', async () => {
    const { RequestError } = await import('../hooks/use-mux-api')
    for (const [err, message] of [
      [
        new RequestError(409, 'exists', 'x'),
        'A tmux session of that name already exists',
      ],
      [
        new RequestError(400, 'invalid_name', 'x'),
        "This name can't be used. Avoid : . * ? [ \\ and a leading = or -",
      ],
      [new RequestError(500, '', 'x'), 'Could not rename the tmux session'],
      [new Error('lost'), 'Could not rename the tmux session'],
    ] as const) {
      const a = actions({ onRename: vi.fn(async () => Promise.reject(err)) })
      const { unmount } = renderWith(a)
      openMenu('work')
      fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
      const input = screen.getByRole('textbox', {
        name: 'New name for tmux session work',
      })
      fireEvent.change(input, { target: { value: 'main' } })
      fireEvent.click(screen.getByRole('button', { name: 'Save' }))
      expect(await screen.findByRole('alert')).toHaveTextContent(message)
      // Typing again clears the message
      fireEvent.change(input, { target: { value: 'main2' } })
      expect(screen.queryByRole('alert')).toBeNull()
      unmount()
    }
  })

  // The header's own button (the name, collapsing the group)
  const header = (name: string) =>
    within(screen.getByRole('region', { name })).getAllByRole('button')[0]
  const menuItemNames = () =>
    within(screen.getByRole('menu'))
      .getAllByRole('menuitem')
      .map((i) => i.textContent)

  it('a right click on a header opens its menu, with the … menu items', () => {
    const a = actions()
    renderWith(a)
    openMenu('work')
    const fromButton = menuItemNames()
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(screen.queryByRole('menu')).toBeNull()
    // Prevented: the browser's own menu does not show
    expect(
      fireEvent.contextMenu(header('work'), { clientX: 20, clientY: 30 }),
    ).toBe(false)
    expect(
      screen.getByRole('menu', { name: 'Actions for tmux session work' }),
    ).toBeInTheDocument()
    expect(menuItemNames()).toEqual(fromButton)
    // Opened by the pointer: the menu box has focus, not an item
    expect(screen.getByRole('menu')).toHaveFocus()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Close' }))
    expect(a.onClose).toHaveBeenCalledWith('$3')
    expect(screen.queryByRole('menu')).toBeNull()
    // A click still toggles the group
    fireEvent.click(header('work'))
    expect(header('work')).toHaveAttribute('aria-expanded', 'false')
  })

  it('Shift+F10 and the menu key open it at the row, its first item focused', () => {
    renderWith(actions())
    const row = header('work')
    fireEvent.keyDown(row, { key: 'F10' })
    fireEvent.keyDown(row, { key: 'Enter', shiftKey: true })
    expect(screen.queryByRole('menu')).toBeNull()
    expect(fireEvent.keyDown(row, { key: 'F10', shiftKey: true })).toBe(false)
    expect(screen.getByRole('menuitem', { name: 'Rename' })).toHaveFocus()
    // Escape gives focus back to the row
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(screen.queryByRole('menu')).toBeNull()
    expect(row).toHaveFocus()
    fireEvent.keyDown(row, { key: 'ContextMenu' })
    expect(
      screen.getByRole('menu', { name: 'Actions for tmux session work' }),
    ).toBeInTheDocument()
  })

  it('a header with no item to offer leaves the browser its own menu', () => {
    renderWith(undefined)
    const row = header('work')
    expect(fireEvent.contextMenu(row)).toBe(true)
    expect(fireEvent.keyDown(row, { key: 'F10', shiftKey: true })).toBe(true)
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('opens no menu while a group is renamed, nor on a long press', () => {
    renderWith(actions())
    // A touch screen's long press: the … button is the way there
    const press = createEvent.contextMenu(header('main'))
    Object.defineProperty(press, 'pointerType', { value: 'touch' })
    fireEvent(header('main'), press)
    expect(press.defaultPrevented).toBe(false)
    expect(screen.queryByRole('menu')).toBeNull()
    openMenu('work')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }))
    expect(fireEvent.contextMenu(header('main'))).toBe(true)
    expect(
      fireEvent.keyDown(header('main'), { key: 'F10', shiftKey: true }),
    ).toBe(true)
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('the mobile sheet has the New button too', () => {
    const a = actions({ kind: 'workspace' as const })
    renderWith(a, { isMobile: true })
    fireEvent.click(screen.getByRole('button', { name: 'New workspace' }))
    expect(a.onNew).toHaveBeenCalled()
  })
})

describe('SessionSidebar — worktree actions', () => {
  const REPO: Session = {
    id: 'w1:t1',
    name: 'shell',
    icon: '💻',
    description: '',
    groupId: 'w1',
  }
  const WT: Session = { ...REPO, id: 'w2:t1', groupId: 'w2' }
  const actions = (over = {}) => ({
    kind: 'workspace' as const,
    onNew: vi.fn(),
    onRename: vi.fn(async () => {}),
    onClose: vi.fn(),
    canRename: () => true,
    ...over,
  })
  const worktrees = () => ({
    onNewWorktree: vi.fn(),
    onOpenWorktree: vi.fn(),
    onRemoveWorktree: vi.fn(),
  })

  beforeEach(() => localStorage.clear())

  const renderWith = (groupActions: ReturnType<typeof actions>) =>
    render(
      <SessionSidebar
        sessions={[REPO, WT]}
        groups={[
          {
            id: 'w1',
            name: 'repo',
            worktree: { linked: false, branch: 'main' },
          },
          {
            id: 'w2',
            name: 'feature',
            worktree: { linked: true, branch: 'feat/Very-Long-Name' },
          },
        ]}
        activeId="w1:t1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        groupActions={groupActions}
      />,
    )

  const openMenu = (name: string) =>
    fireEvent.click(
      screen.getByRole('button', { name: `Actions for workspace ${name}` }),
    )

  it('indents a linked worktree under its open repository checkout', () => {
    render(
      <SessionSidebar
        sessions={[REPO, WT]}
        groups={[
          { id: 'w1', name: 'repo', worktree: { linked: false } },
          {
            id: 'w2',
            name: 'feature',
            worktree: { linked: true, parent: 'w1' },
          },
          {
            id: 'w3',
            name: 'orphan',
            worktree: { linked: true, parent: 'w9' },
          },
        ]}
        activeId="w1:t1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
      />,
    )
    const section = (name: string) =>
      screen.getByRole('region', { name }).className
    expect(section('feature')).toContain('border-l')
    expect(section('repo')).not.toContain('border-l')
    // The line between workspaces does not cut a worktree off its checkout
    expect(section('feature')).not.toContain('border-t')
    expect(section('orphan')).toContain('border-t')
    // A parent not in the list: not indented under some other workspace
    expect(section('orphan')).not.toContain('border-l')
  })

  it('does not indent a worktree while filtering hides its checkout', () => {
    const working: Session = {
      ...WT,
      panes: [
        { id: 'p1', label: 'p1', hasAgent: true, agentStatus: 'working' },
      ],
    }
    render(
      <SessionSidebar
        sessions={[REPO, working]}
        groups={[
          { id: 'w1', name: 'repo', worktree: { linked: false } },
          {
            id: 'w2',
            name: 'feature',
            worktree: { linked: true, parent: 'w1' },
          },
        ]}
        activeId="w1:t1"
        filter="working"
        onFilterChange={vi.fn()}
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
      />,
    )
    expect(screen.queryByRole('region', { name: 'repo' })).toBeNull()
    expect(
      screen.getByRole('region', { name: 'feature' }).className,
    ).not.toContain('border-l')
  })

  it('shows the hidden characters of a worktree branch', () => {
    render(
      <SessionSidebar
        sessions={[REPO, WT]}
        groups={[
          { id: 'w1', name: 'repo' },
          {
            id: 'w2',
            name: 'feature',
            worktree: { linked: true, branch: 'fe\u202eat' },
          },
        ]}
        activeId="w1:t1"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
      />,
    )
    expect(screen.getByTitle('fe⟨U+202E⟩at')).toHaveTextContent(
      'branch fe⟨U+202E⟩at',
    )
  })

  it('offers no worktree item without the callbacks', () => {
    renderWith(actions())
    openMenu('feature')
    expect(screen.queryByRole('menuitem', { name: 'New worktree' })).toBeNull()
    expect(screen.queryByRole('menuitem', { name: 'Open worktree' })).toBeNull()
    expect(
      screen.queryByRole('menuitem', { name: 'Remove worktree' }),
    ).toBeNull()
  })

  it('offers Remove on a linked worktree only', () => {
    const w = worktrees()
    renderWith(actions(w))
    openMenu('repo')
    expect(
      screen.queryByRole('menuitem', { name: 'Remove worktree' }),
    ).toBeNull()
    fireEvent.click(screen.getByRole('menuitem', { name: 'New worktree' }))
    expect(w.onNewWorktree).toHaveBeenCalledWith('w1')
    openMenu('feature')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Remove worktree' }))
    expect(w.onRemoveWorktree).toHaveBeenCalledWith('w2')
    // A linked worktree is no source for New or Open
    openMenu('feature')
    expect(screen.queryByRole('menuitem', { name: 'New worktree' })).toBeNull()
    expect(screen.queryByRole('menuitem', { name: 'Open worktree' })).toBeNull()
    openMenu('repo')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Open worktree' }))
    expect(w.onOpenWorktree).toHaveBeenCalledWith('w1')
  })

  it('shows a worktree being removed, with no menu and its tabs out of reach', () => {
    const w = worktrees()
    renderWith(actions({ ...w, removingIds: new Set(['w2']) }))
    const section = screen.getByRole('region', { name: 'feature' })
    expect(section).toHaveAttribute('aria-busy', 'true')
    expect(within(section).getByRole('status')).toHaveTextContent('Removing…')
    expect(
      screen.queryByRole('button', { name: 'Actions for workspace feature' }),
    ).toBeNull()
    // No menu at the pointer either
    const header = within(section).getByRole('button', { name: /^feature/ })
    expect(fireEvent.contextMenu(header)).toBe(true)
    expect(screen.queryByRole('menu')).toBeNull()
    // The tabs fade, inert
    const tabs = section.querySelector('[inert]')!
    expect(tabs).toHaveClass('opacity-50')
    expect(tabs).toHaveTextContent('shell')
    // The checkout beside it is untouched
    const repo = screen.getByRole('region', { name: 'repo' })
    expect(repo).not.toHaveAttribute('aria-busy')
    expect(repo.querySelector('[inert]')).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Actions for workspace repo' }),
    ).toBeInTheDocument()
  })

  it('closes the menu of a worktree once its removal starts', () => {
    const w = worktrees()
    const p = {
      sessions: [REPO, WT],
      groups: [
        { id: 'w1', name: 'repo' },
        { id: 'w2', name: 'feature', worktree: { linked: true } },
      ],
      activeId: 'w1:t1',
      onSelect: vi.fn(),
      onAdd: vi.fn(),
      onRemove: vi.fn(),
    }
    const { rerender } = render(
      <SessionSidebar {...p} groupActions={actions(w)} />,
    )
    const header = within(
      screen.getByRole('region', { name: 'feature' }),
    ).getByRole('button', { name: /^feature/ })
    fireEvent.contextMenu(header, { clientX: 5, clientY: 5 })
    expect(screen.getByRole('menu')).toBeInTheDocument()
    rerender(
      <SessionSidebar
        {...p}
        groupActions={actions({ ...w, removingIds: new Set(['w2']) })}
      />,
    )
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('shows a worktree being removed in the compact layout', () => {
    const w = worktrees()
    render(
      <SessionSidebar
        sessions={[REPO, WT]}
        groups={[
          { id: 'w1', name: 'repo' },
          { id: 'w2', name: 'feature', worktree: { linked: true } },
        ]}
        activeId="w1:t1"
        layout="compact"
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        groupActions={actions({ ...w, removingIds: new Set(['w2']) })}
      />,
    )
    const row = screen.getByRole('button', { name: /^feature, .*Removing…/ })
    expect(row.closest('[aria-busy="true"]')).not.toBeNull()
    // Nothing to rename it to while it goes
    fireEvent.doubleClick(row)
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Actions for workspace feature' }),
    ).toBeNull()
  })

  it('shows a worktree being removed in the collapsed rail', () => {
    const w = worktrees()
    render(
      <SessionSidebar
        sessions={[REPO, WT]}
        groups={[
          { id: 'w1', name: 'repo' },
          {
            id: 'w2',
            name: 'feature',
            worktree: { linked: true, branch: 'feat/x' },
          },
        ]}
        activeId="w1:t1"
        isCollapsed
        onSelect={vi.fn()}
        onAdd={vi.fn()}
        onRemove={vi.fn()}
        groupActions={actions({ ...w, removingIds: new Set(['w2']) })}
      />,
    )
    const section = screen.getByRole('region', { name: 'feature' })
    expect(section).toHaveAttribute('aria-busy', 'true')
    expect(within(section).getByRole('status')).toHaveTextContent('Removing…')
    expect(within(section).getByText('feature')).toHaveAttribute(
      'title',
      'feature\nfeat/x\nRemoving…',
    )
    expect(section.querySelector('[inert]')).toHaveClass('opacity-50')
    const repo = screen.getByRole('region', { name: 'repo' })
    expect(repo).not.toHaveAttribute('aria-busy')
    expect(within(repo).getByText('repo')).toHaveAttribute('title', 'repo')
  })

  it("opens a group's session history from its menu", () => {
    const onOpenHistory = vi.fn()
    renderWith(actions({ onOpenHistory }))
    openMenu('feature')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Session history' }))
    expect(onOpenHistory).toHaveBeenCalledWith('w2')
  })

  it('offers no history without the files routes', () => {
    renderWith(actions())
    openMenu('repo')
    expect(
      screen.queryByRole('menuitem', { name: 'Session history' }),
    ).toBeNull()
  })

  it('shows the branch under the name, in its own case, with a title', () => {
    renderWith(actions())
    const branch = screen.getByTitle('feat/Very-Long-Name')
    expect(branch).toHaveTextContent('feat/Very-Long-Name')
    expect(branch.className).toContain('normal-case')
    expect(branch).toHaveClass('truncate')
    // Its own line: a sibling of the name, in a column
    const name = branch.previousElementSibling!
    expect(name).toHaveTextContent('feature')
    expect(name).toHaveClass('truncate')
    expect(branch.parentElement).toHaveClass('flex-col')
    expect(screen.getByTitle('main')).toHaveTextContent('main')
  })

  it('shows the menu button on hover, focus or while open; always on a phone', () => {
    const { unmount } = renderWith(actions())
    const holder = screen
      .getByRole('button', { name: 'Actions for workspace repo' })
      .closest('.opacity-0')
    expect(holder).toHaveClass(
      'group-hover/grouphdr:opacity-100',
      'group-focus-within/grouphdr:opacity-100',
      'has-[[aria-expanded=true]]:opacity-100',
    )
    unmount()
    render(
      <SessionSidebar
        sessions={[REPO, WT]}
        groups={[{ id: 'w1', name: 'repo' }]}
        activeId="w1:t1"
        onSelect={vi.fn()}
        groupActions={actions()}
        isMobile
        isOpen
        onClose={vi.fn()}
      />,
    )
    const button = screen.getByRole('button', {
      name: 'Actions for workspace repo',
    })
    expect(button.closest('.opacity-0')).toBeNull()
  })

  it('keeps the branch sr-only label inside the truncated name', () => {
    renderWith(actions())
    // An absolute sr-only label with no positioned ancestor inside the
    // truncation escapes its overflow and scrolls the list sideways.
    const label = screen
      .getByTitle('feat/Very-Long-Name')
      .querySelector('.sr-only')!
    const name = label.closest('.truncate')!
    expect(name.className).toContain('relative')
  })
})

describe('SessionSidebar — reorder', () => {
  const tab = (id: string, name: string, groupId = 'main'): Session => ({
    id,
    key: `@${name}`,
    name,
    icon: '💻',
    description: '',
    groupId,
  })
  const TABS = [
    tab('1', 'a'),
    tab('2', 'b'),
    tab('4', 'c'),
    tab('$3:0', 'x', '$3'),
  ]
  const GROUPS: SessionGroup[] = [
    { id: 'main', name: 'main' },
    { id: '$3', name: 'work' },
  ]
  const reorderOf = (over = {}) => ({
    tabs: true,
    groups: true,
    moving: false,
    onMoveTab: vi.fn(),
    onMoveGroup: vi.fn(),
    ...over,
  })
  const groupActions = {
    kind: 'workspace' as const,
    onNew: vi.fn(),
    onRename: vi.fn(async () => {}),
    onClose: vi.fn(),
    canRename: () => true,
  }
  const props = (over = {}) => ({
    sessions: TABS,
    groups: GROUPS,
    activeId: '2',
    onSelect: vi.fn(),
    onAdd: vi.fn(),
    onRemove: vi.fn(),
    onUpdate: vi.fn(),
    groupActions,
    ...over,
  })
  // The drag handlers sit on a wrapper round the row, which a touch screen
  // slides inside it
  const row = (name: string) =>
    rowButton(name).parentElement!.parentElement as HTMLElement
  const rowButton = (name: string) =>
    screen
      .getByText(name, { selector: 'span' })
      .closest('button') as HTMLElement
  // jsdom has no DragEvent, so a drag event's clientY is set by hand
  const dragAt = (
    type: 'dragOver' | 'drop',
    el: HTMLElement,
    clientY: number,
  ) => {
    const ev = createEvent[type](el, { dataTransfer: dt() })
    Object.defineProperty(ev, 'clientY', { value: clientY })
    fireEvent(el, ev)
  }
  const dt = () => ({ setData: vi.fn(), effectAllowed: '', dropEffect: '' })

  beforeEach(() => localStorage.clear())

  it('says why a move was refused', () => {
    const err = (code: string) => new RequestError(400, code, code)
    expect(moveProblem(err('busy'), tFor('en'))).toBe(
      'Another move is running; try again',
    )
    expect(moveProblem(err('invalid_index'), tFor('en'))).toBe(
      'The list changed; try again',
    )
    expect(moveProblem(err('linked_worktree'), tFor('en'))).toBe(
      "A worktree moves with its repository's workspace",
    )
    expect(moveProblem(err('unsupported'), tFor('en'))).toBe(
      'Reordering is not supported here',
    )
    expect(moveProblem(err('other'), tFor('en'))).toBe('Could not move')
    expect(moveProblem(new Error('x'), tFor('en'))).toBe('Could not move')
  })

  it('drags a tab within its group, before or after the row under it', () => {
    const r = reorderOf()
    render(<SessionSidebar {...props({ reorder: r })} />)
    const c = row('c')
    expect(c).toHaveAttribute('draggable', 'true')
    const data = dt()
    fireEvent.dragStart(c, { dataTransfer: data })
    expect(data.setData).toHaveBeenCalledWith('text/x-termote-tab', '4')
    // The top half of a: before it; the line shows there
    dragAt('dragOver', row('a'), 0)
    dragAt('dragOver', row('a'), 0)
    expect(row('a').querySelector('.-top-px')).not.toBeNull()
    dragAt('drop', row('a'), 0)
    expect(r.onMoveTab).toHaveBeenCalledWith('4', 0)
    expect(row('a').querySelector('.bg-accent')).toBeNull()
    // The bottom half of b: after it
    fireEvent.dragStart(row('a'), { dataTransfer: dt() })
    dragAt('dragOver', row('b'), 5)
    expect(row('b').querySelector('.-bottom-px')).not.toBeNull()
    dragAt('drop', row('b'), 5)
    expect(r.onMoveTab).toHaveBeenLastCalledWith('1', 1)
    // A drop on itself sends nothing; drag end clears
    fireEvent.dragStart(row('b'), { dataTransfer: dt() })
    dragAt('drop', row('b'), 0)
    fireEvent.dragEnd(row('b'))
    expect(r.onMoveTab).toHaveBeenCalledTimes(2)
  })

  it('takes no drop from another group, nor without a drag', () => {
    const r = reorderOf()
    render(<SessionSidebar {...props({ reorder: r, activeId: '1' })} />)
    dragAt('drop', row('a'), 0)
    fireEvent.dragStart(row('a'), { dataTransfer: dt() })
    dragAt('dragOver', row('x'), 0)
    dragAt('drop', row('x'), 0)
    expect(r.onMoveTab).not.toHaveBeenCalled()
    // A single tab in its group cannot be dragged
    expect(row('x')).not.toHaveAttribute('draggable')
  })

  it('moves a tab with Alt+Arrow, and focus follows it once moved', () => {
    const r = reorderOf()
    const { rerender } = render(<SessionSidebar {...props({ reorder: r })} />)
    const b = rowButton('b')
    expect(b).toHaveAttribute('aria-keyshortcuts', 'Alt+ArrowUp Alt+ArrowDown')
    fireEvent.keyDown(b, { key: 'ArrowUp' })
    fireEvent.keyDown(b, { key: 'Enter', altKey: true })
    expect(r.onMoveTab).not.toHaveBeenCalled()
    fireEvent.keyDown(b, { key: 'ArrowUp', altKey: true })
    expect(r.onMoveTab).toHaveBeenCalledWith('2', 0)
    fireEvent.keyDown(b, { key: 'ArrowDown', altKey: true })
    expect(r.onMoveTab).toHaveBeenLastCalledWith('2', 2)
    // At the top, Alt+Up does nothing
    fireEvent.keyDown(rowButton('a'), {
      key: 'ArrowUp',
      altKey: true,
    })
    expect(r.onMoveTab).toHaveBeenCalledTimes(2)
    // The move is in: b has another id, and the focus is on its row
    rerender(<SessionSidebar {...props({ reorder: { ...r, moving: true } })} />)
    const moved = [tab('1', 'b'), tab('2', 'a'), tab('4', 'c'), TABS[3]]
    moved[0].key = '@b'
    moved[1].key = '@a'
    rerender(<SessionSidebar {...props({ sessions: moved, reorder: r })} />)
    expect(rowButton('b')).toHaveFocus()
  })

  it('shows no control while filtered, sorted, or without the caps', () => {
    for (const over of [
      { reorder: reorderOf({ tabs: false, groups: false }) },
      { reorder: reorderOf(), sortBlockedFirst: true },
      {},
    ]) {
      const { unmount } = render(<SessionSidebar {...props(over)} />)
      expect(row('a')).not.toHaveAttribute('draggable')
      fireEvent.keyDown(rowButton('a'), {
        key: 'ArrowDown',
        altKey: true,
      })
      fireEvent.click(
        screen.getByRole('button', { name: 'Actions for workspace main' }),
      )
      expect(screen.queryByRole('menuitem', { name: 'Move down' })).toBeNull()
      unmount()
    }
  })

  it('says what to undo while the list is sorted or filtered', () => {
    expect(reorderPausedHint(tFor('en'), false, true)).toBe(
      'Turn off Blocked sessions first in Settings to reorder',
    )
    expect(reorderPausedHint(tFor('en'), true, false)).toBe(
      'Show All to reorder',
    )
    expect(reorderPausedHint(tFor('en'), true, true)).toBe(
      'Show All and turn off Blocked sessions first to reorder',
    )
    const hint = 'Turn off Blocked sessions first in Settings to reorder'
    const { rerender } = render(
      <SessionSidebar
        {...props({ reorder: reorderOf(), sortBlockedFirst: true })}
      />,
    )
    fireEvent.click(
      screen.getByRole('button', { name: 'Actions for workspace main' }),
    )
    expect(screen.getByRole('menuitem', { name: hint })).toBeDisabled()
    rerender(
      <SessionSidebar
        {...props({
          reorder: reorderOf(),
          sortBlockedFirst: true,
          isMobile: true,
        })}
      />,
    )
    const current = within(
      screen.getByRole('region', { name: 'Current session' }),
    )
    expect(current.getByText(hint)).toBeInTheDocument()
    fireEvent.click(current.getByRole('button', { name: 'Actions for b' }))
    expect(screen.queryByRole('menuitem', { name: 'Move up' })).toBeNull()
    // Nothing to undo when the server cannot move anything here
    rerender(
      <SessionSidebar
        {...props({
          reorder: reorderOf({ tabs: false, groups: false }),
          sortBlockedFirst: true,
          isMobile: true,
        })}
      />,
    )
    expect(screen.queryByText(hint)).toBeNull()
    // Nor a single tab in a group that cannot move
    rerender(
      <SessionSidebar
        {...props({
          reorder: reorderOf({ groups: false }),
          sortBlockedFirst: true,
          isMobile: true,
          activeId: '$3:0',
        })}
      />,
    )
    expect(screen.queryByText(hint)).toBeNull()
  })

  it('moves a group from its menu, disabled at the ends, never a linked worktree', () => {
    const r = reorderOf()
    const groups: SessionGroup[] = [
      ...GROUPS,
      { id: 'w9', name: 'wt', worktree: { linked: true } },
    ]
    render(
      <SessionSidebar
        {...props({
          reorder: r,
          groups,
          sessions: [...TABS, tab('w9:t1', 'y', 'w9')],
        })}
      />,
    )
    const open = (name: string) =>
      fireEvent.click(
        screen.getByRole('button', { name: `Actions for workspace ${name}` }),
      )
    open('main')
    expect(screen.getByRole('menuitem', { name: 'Move up' })).toBeDisabled()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Move down' }))
    expect(r.onMoveGroup).toHaveBeenCalledWith('main', 1)
    open('work')
    expect(screen.getByRole('menuitem', { name: 'Move down' })).toBeDisabled()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Move up' }))
    expect(r.onMoveGroup).toHaveBeenLastCalledWith('$3', 0)
    open('wt')
    expect(screen.queryByRole('menuitem', { name: 'Move up' })).toBeNull()
  })

  it('drags a group header among the groups that can move', () => {
    const r = reorderOf()
    render(<SessionSidebar {...props({ reorder: r })} />)
    const header = (name: string) =>
      screen.getByRole('region', { name }).firstElementChild as HTMLElement
    const data = dt()
    fireEvent.dragStart(header('work'), { dataTransfer: data })
    expect(data.setData).toHaveBeenCalledWith('text/x-termote-group', '$3')
    // A tab row takes no group
    dragAt('dragOver', row('a'), 0)
    expect(row('a').querySelector('.bg-accent')).toBeNull()
    dragAt('dragOver', header('main'), 0)
    dragAt('drop', header('main'), 0)
    expect(r.onMoveGroup).toHaveBeenCalledWith('$3', 0)
  })

  // main's worktree wt is drawn under it and moves with it
  const NESTED: SessionGroup[] = [
    { id: 'main', name: 'main', worktree: { linked: false } },
    { id: 'w9', name: 'wt', worktree: { linked: true, parent: 'main' } },
    { id: '$3', name: 'work' },
  ]

  it('draws the line after a group below its worktrees, where the drop lands', () => {
    const r = reorderOf()
    render(
      <SessionSidebar
        {...props({
          reorder: r,
          groups: NESTED,
          sessions: [...TABS, tab('w9:t1', 'y', 'w9')],
        })}
      />,
    )
    const region = (name: string) => screen.getByRole('region', { name })
    const header = (name: string) =>
      region(name).firstElementChild as HTMLElement
    const line = (el: HTMLElement) => el.querySelector(':scope > .bg-accent')
    fireEvent.dragStart(header('work'), { dataTransfer: dt() })
    dragAt('dragOver', header('main'), 5)
    expect(line(region('wt'))).not.toBeNull()
    expect(line(header('main'))).toBeNull()
    expect(line(region('main'))).toBeNull()
    dragAt('dragOver', header('main'), 0)
    expect(line(header('main'))).not.toBeNull()
    expect(line(region('wt'))).toBeNull()
    // work already sits after main's block: dropping there moves nothing
    dragAt('drop', header('main'), 5)
    expect(r.onMoveGroup).not.toHaveBeenCalled()
    // Collapsed, main is drawn alone: the line is at its own end
    fireEvent.click(header('main').querySelector('button[aria-expanded]')!)
    fireEvent.dragStart(header('work'), { dataTransfer: dt() })
    dragAt('dragOver', header('main'), 5)
    expect(line(region('main'))).not.toBeNull()
  })

  it('hides a collapsed checkout’s worktrees, its badge speaking for them', () => {
    const groups: SessionGroup[] = [
      { ...NESTED[0], agentStatus: 'working' },
      { ...NESTED[1], agentStatus: 'blocked' },
      NESTED[2],
    ]
    render(
      <SessionSidebar
        {...props({
          groups,
          sessions: [...TABS, tab('w9:t1', 'y', 'w9')],
        })}
      />,
    )
    const toggle = () =>
      screen
        .getByRole('region', { name: 'main' })
        .querySelector('button[aria-expanded]') as HTMLElement
    const badge = () =>
      toggle().querySelector('[role="img"]')?.getAttribute('data-status')
    expect(screen.getByRole('region', { name: 'wt' })).toBeInTheDocument()
    expect(badge()).toBe('working')
    fireEvent.click(toggle())
    expect(screen.queryByRole('region', { name: 'wt' })).toBeNull()
    expect(screen.getByRole('region', { name: 'work' })).toBeInTheDocument()
    expect(badge()).toBe('blocked')
    fireEvent.click(toggle())
    expect(screen.getByRole('region', { name: 'wt' })).toBeInTheDocument()
  })

  it('mobile: Move up and down in the current session menu', () => {
    const r = reorderOf()
    const { rerender } = render(
      <SessionSidebar {...props({ reorder: r, isMobile: true })} />,
    )
    const pick = (name: string, item: string) => {
      fireEvent.click(
        within(
          screen.getByRole('region', { name: 'Current session' }),
        ).getByRole('button', { name: `Actions for ${name}` }),
      )
      return screen.getByRole('menuitem', { name: item })
    }
    fireEvent.click(pick('b', 'Move up'))
    expect(r.onMoveTab).toHaveBeenCalledWith('2', 0)
    fireEvent.click(pick('b', 'Move down'))
    expect(r.onMoveTab).toHaveBeenLastCalledWith('2', 2)
    rerender(
      <SessionSidebar
        {...props({ reorder: r, isMobile: true, activeId: '1' })}
      />,
    )
    expect(pick('a', 'Move up')).toBeDisabled()
    rerender(
      <SessionSidebar
        {...props({ reorder: r, isMobile: true, activeId: '4' })}
      />,
    )
    expect(pick('c', 'Move down')).toBeDisabled()
    // Group headers are not dragged on a phone
    expect(
      screen.getByRole('region', { name: 'main' }).firstElementChild,
    ).not.toHaveAttribute('draggable')
  })

  it('an edit follows its tab when the id shifts, and closes when it is gone', () => {
    const onUpdate = vi.fn()
    const { rerender } = render(<SessionSidebar {...props({ onUpdate })} />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit c' }))
    // c moved from 4 to 1, a and b shifted down
    const shifted = [
      { ...tab('1', 'c') },
      { ...tab('2', 'a') },
      { ...tab('3', 'b') },
      TABS[3],
    ]
    rerender(<SessionSidebar {...props({ onUpdate, sessions: shifted })} />)
    const input = screen.getByRole('textbox', { name: 'Session name' })
    expect(input).toHaveValue('c')
    fireEvent.change(input, { target: { value: 'c2' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(onUpdate).toHaveBeenCalledWith('1', { name: 'c2' })
    fireEvent.click(screen.getByRole('button', { name: 'Edit a' }))
    rerender(
      <SessionSidebar
        {...props({ onUpdate, sessions: [shifted[0], shifted[2], TABS[3]] })}
      />,
    )
    expect(screen.queryByRole('textbox', { name: 'Session name' })).toBeNull()
  })
})

describe('SessionSidebar — search', () => {
  const tab = (
    id: string,
    name: string,
    groupId: string,
    over: Partial<Session> = {},
  ): Session => ({
    id,
    key: `@${name}`,
    name,
    icon: '💻',
    description: '',
    groupId,
    ...over,
  })
  const TABS: Session[] = [
    tab('1', 'api', 'g1', { commands: ['vim'] }),
    tab('2', 'web', 'g1', {
      description: 'Frontend',
      hasAgent: true,
      agentStatus: 'blocked',
    }),
    tab('3', 'docs', 'g2'),
    tab('4', 'notes', 'g2'),
  ]
  const GROUPS: SessionGroup[] = [
    { id: 'g1', name: 'shop' },
    { id: 'g2', name: 'blog' },
  ]
  const props = (over = {}) => ({
    sessions: TABS,
    groups: GROUPS,
    activeId: '1',
    onSelect: vi.fn(),
    onAdd: vi.fn(),
    ...over,
  })
  const rowNames = () =>
    TABS.map((t) => t.name).filter((n) =>
      screen.queryByText(n, { selector: 'span' }),
    )
  const open = () =>
    fireEvent.click(screen.getByRole('button', { name: 'Search sessions' }))
  const type = (q: string) =>
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: q } })

  beforeEach(() => localStorage.clear())

  it('has no search for a single session', () => {
    render(<SessionSidebar {...props({ sessions: [TABS[0]], groups: [] })} />)
    expect(screen.queryByRole('button', { name: 'Search sessions' })).toBeNull()
  })

  it('opens a focused box from the magnifier, and closes it cleared', () => {
    render(<SessionSidebar {...props()} />)
    expect(screen.queryByRole('searchbox')).toBeNull()
    open()
    const box = screen.getByRole('searchbox', { name: 'Find a session' })
    expect(box).toHaveFocus()
    type('api')
    expect(rowNames()).toEqual(['api'])
    fireEvent.click(screen.getByRole('button', { name: 'Close the search' }))
    expect(screen.queryByRole('searchbox')).toBeNull()
    expect(rowNames()).toEqual(['api', 'web', 'docs', 'notes'])
    open()
    expect(screen.getByRole('searchbox')).toHaveValue('')
  })

  it('matches descriptions, processes and group names', () => {
    render(<SessionSidebar {...props()} />)
    open()
    type('frontend')
    expect(rowNames()).toEqual(['web'])
    type('VIM')
    expect(rowNames()).toEqual(['api'])
    type('blog')
    expect(rowNames()).toEqual(['docs', 'notes'])
    expect(screen.queryByRole('region', { name: 'shop' })).toBeNull()
  })

  it('narrows the status filter, and Show all clears both', () => {
    const onFilterChange = vi.fn()
    render(
      <SessionSidebar {...props({ filter: 'needs-you', onFilterChange })} />,
    )
    expect(rowNames()).toEqual(['web'])
    open()
    type('api')
    expect(screen.getByText('No sessions match')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Show all' }))
    expect(onFilterChange).toHaveBeenCalledWith('all')
    expect(screen.getByRole('searchbox')).toHaveValue('')
  })

  it('shows the empty state with no filter bar', () => {
    render(<SessionSidebar {...props()} />)
    open()
    type('zzz')
    fireEvent.click(screen.getByRole('button', { name: 'Show all' }))
    expect(rowNames()).toHaveLength(4)
  })

  it('opens a collapsed group holding a match, and leaves it collapsed after', () => {
    localStorage.setItem(
      'termote-group-collapsed',
      JSON.stringify({ g2: true }),
    )
    render(<SessionSidebar {...props()} />)
    expect(rowNames()).toEqual(['api', 'web'])
    open()
    type('docs')
    expect(rowNames()).toEqual(['docs'])
    const header = within(
      screen.getByRole('region', { name: 'blog' }),
    ).getByRole('button', { expanded: true })
    expect(header).toBeDisabled()
    type('')
    expect(rowNames()).toEqual(['api', 'web'])
  })

  it('pauses reordering while searching', () => {
    const reorder = {
      tabs: true,
      groups: true,
      moving: false,
      onMoveTab: vi.fn(),
      onMoveGroup: vi.fn(),
    }
    render(<SessionSidebar {...props({ reorder })} />)
    const rowOf = (n: string) =>
      screen.getByText(n, { selector: 'span' }).closest('button')!
        .parentElement!.parentElement!
    expect(rowOf('api')).toHaveAttribute('draggable', 'true')
    open()
    type('a')
    expect(rowOf('api')).not.toHaveAttribute('draggable')
    type('')
    expect(rowOf('api')).toHaveAttribute('draggable', 'true')
  })

  it('says what to undo, the search included', () => {
    expect(reorderPausedHint(tFor('en'), false, false, true)).toBe(
      'Clear the search to reorder',
    )
    expect(reorderPausedHint(tFor('en'), true, false, true)).toBe(
      'Clear the search and Show All to reorder',
    )
    expect(reorderPausedHint(tFor('en'), false, true, true)).toBe(
      'Clear the search and turn off Blocked sessions first to reorder',
    )
    expect(reorderPausedHint(tFor('en'), true, true, true)).toBe(
      'Clear the search, Show All and turn off Blocked sessions first to reorder',
    )
  })

  it('Enter opens the first row on screen and keeps the search', () => {
    const onSelect = vi.fn()
    render(<SessionSidebar {...props({ onSelect })} />)
    open()
    // docs and notes, the group's name
    type('blog')
    fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'Enter' })
    expect(onSelect).toHaveBeenCalledWith('3')
    expect(screen.getByRole('searchbox')).toHaveValue('blog')
  })

  it('ArrowDown moves to the first row', () => {
    render(<SessionSidebar {...props()} />)
    open()
    type('notes')
    fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'ArrowDown' })
    expect(
      screen.getByText('notes', { selector: 'span' }).closest('button'),
    ).toHaveFocus()
  })

  it('Enter does nothing in an empty box', () => {
    const onSelect = vi.fn()
    render(<SessionSidebar {...props({ onSelect })} />)
    open()
    fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'Enter' })
    expect(onSelect).not.toHaveBeenCalled()
  })

  it('Enter skips the row being edited', () => {
    const onSelect = vi.fn()
    render(<SessionSidebar {...props({ onSelect, onUpdate: vi.fn() })} />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit docs' }))
    open()
    type('notes')
    fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'Enter' })
    expect(onSelect).toHaveBeenCalledWith('4')
  })

  it('the box shown again by expanding the sidebar leaves focus alone', () => {
    const { rerender } = render(<SessionSidebar {...props()} />)
    open()
    type('docs')
    rerender(<SessionSidebar {...props({ isCollapsed: true })} />)
    rerender(<SessionSidebar {...props()} />)
    expect(screen.getByRole('searchbox')).toHaveValue('docs')
    expect(screen.getByRole('searchbox')).not.toHaveFocus()
  })

  it('Enter and ArrowDown do nothing without a match', () => {
    const onSelect = vi.fn()
    render(<SessionSidebar {...props({ onSelect })} />)
    open()
    type('zzz')
    const box = screen.getByRole('searchbox')
    fireEvent.keyDown(box, { key: 'Enter' })
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    expect(onSelect).not.toHaveBeenCalled()
    expect(box).toHaveFocus()
  })

  it('a flat list (no groups) is searched too', () => {
    render(<SessionSidebar {...props({ groups: [] })} />)
    open()
    type('web')
    expect(rowNames()).toEqual(['web'])
  })

  it('the collapsed rail lists the matches and says it is filtered', () => {
    const { rerender } = render(<SessionSidebar {...props()} />)
    open()
    type('docs')
    rerender(<SessionSidebar {...props({ isCollapsed: true })} />)
    expect(
      screen.getByRole('button', { name: 'Expand sidebar, filtered' }),
    ).toBeInTheDocument()
    expect(screen.getByTitle('docs')).toBeInTheDocument()
    expect(screen.queryByTitle('api')).toBeNull()
  })

  it('adding a session clears the search', () => {
    render(<SessionSidebar {...props()} />)
    open()
    type('zzz')
    fireEvent.click(screen.getByTitle('Add new session'))
    const input = screen.getByPlaceholderText('Session name')
    fireEvent.change(input, { target: { value: 'new' } })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(screen.getByRole('searchbox')).toHaveValue('')
  })

  it('a new group clears the search', () => {
    const onNew = vi.fn()
    render(
      <SessionSidebar
        {...props({
          groupActions: {
            kind: 'workspace' as const,
            onNew,
            onRename: vi.fn(async () => {}),
            onClose: vi.fn(),
            canRename: () => true,
          },
        })}
      />,
    )
    open()
    type('zzz')
    fireEvent.click(screen.getByRole('button', { name: 'New workspace' }))
    expect(onNew).toHaveBeenCalled()
    expect(screen.getByRole('searchbox')).toHaveValue('')
  })

  describe('mobile sheet', () => {
    const mobile = (over = {}) =>
      props({ isMobile: true, isOpen: true, onClose: vi.fn(), ...over })
    const names = () =>
      TABS.map((t) => t.id).filter((id) =>
        screen.queryByTestId(`swipeable-${id}`),
      )

    it('opens without a box; the magnifier sits in the header', () => {
      render(<SessionSidebar {...mobile()} />)
      expect(screen.queryByRole('searchbox')).toBeNull()
      open()
      expect(screen.getByRole('searchbox')).toHaveFocus()
      type('web')
      expect(names()).toEqual(['2'])
    })

    it('closing the sheet clears the search', () => {
      const { rerender } = render(<SessionSidebar {...mobile()} />)
      open()
      type('web')
      rerender(<SessionSidebar {...mobile({ isOpen: false })} />)
      rerender(<SessionSidebar {...mobile()} />)
      expect(screen.queryByRole('searchbox')).toBeNull()
      expect(names()).toEqual(['1', '2', '3', '4'])
    })

    it('ArrowDown has no row to focus', () => {
      render(<SessionSidebar {...mobile()} />)
      open()
      type('web')
      fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'ArrowDown' })
      expect(screen.getByRole('searchbox')).toHaveFocus()
    })
  })
})

describe('SessionSidebar — compact layout', () => {
  const tab = (
    id: string,
    name: string,
    groupId: string,
    over: Partial<Session> = {},
  ): Session => ({
    id,
    key: `@${id}`,
    name,
    icon: '💻',
    description: '',
    groupId,
    ...over,
  })
  const GROUPS: SessionGroup[] = [
    { id: 'main', name: 'main', worktree: { linked: false, branch: 'trunk' } },
    {
      id: 'w9',
      name: 'main-wt',
      worktree: { linked: true, parent: 'main', branch: 'feat/x' },
    },
    { id: '$3', name: 'work', agentStatus: 'blocked' },
  ]
  const TABS = [
    tab('1', 'shell', 'main'),
    tab('2', 'logs', 'main'),
    tab('w9:1', 'edit', 'w9'),
    tab('$3:0', 'build', '$3', { agentStatus: 'blocked', hasAgent: true }),
    tab('$3:1', 'test', '$3'),
  ]
  const groupActions = {
    kind: 'workspace' as const,
    onNew: vi.fn(),
    onRename: vi.fn(async () => {}),
    onClose: vi.fn(),
    canRename: (id: string) => id !== 'w9',
  }
  const reorderOf = (over = {}) => ({
    tabs: true,
    groups: true,
    moving: false,
    onMoveTab: vi.fn(),
    onMoveGroup: vi.fn(),
    ...over,
  })
  const props = (over: Partial<Parameters<typeof SessionSidebar>[0]> = {}) => ({
    sessions: TABS,
    groups: GROUPS,
    activeId: '2',
    onSelect: vi.fn(),
    onAdd: vi.fn(),
    onRemove: vi.fn(),
    onUpdate: vi.fn(),
    groupActions,
    layout: 'compact' as const,
    onSelectGroup: vi.fn(),
    filter: 'all' as const,
    onFilterChange: vi.fn(),
    ...over,
  })
  const row = (name: RegExp) => screen.getByRole('button', { name })
  const groupRows = () => screen.getAllByRole('button', { name: /, \d+ tabs?/ })

  beforeEach(() => localStorage.clear())

  it('lists each workspace on one line, its tabs left to the header', () => {
    const p = props()
    render(<SessionSidebar {...p} />)
    expect(groupRows().map((b) => b.getAttribute('aria-label'))).toEqual([
      'main, 2 tabs, branch trunk',
      'feat/x, 1 tab',
      'work, 2 tabs, Agent blocked',
    ])
    expect(screen.queryByText('shell')).toBeNull()
    expect(row(/^main,/)).toHaveAttribute('aria-current', 'true')
    expect(row(/^work,/)).not.toHaveAttribute('aria-current')
    // A tab is added from the header's bar
    expect(screen.queryByRole('button', { name: 'New session' })).toBeNull()
    expect(
      screen.getByRole('button', { name: 'New workspace' }),
    ).toBeInTheDocument()
  })

  it('fits fifteen workspaces of three tabs each in fifteen rows', () => {
    const groups = Array.from({ length: 15 }, (_, i) => ({
      id: `g${i}`,
      name: `project ${i}`,
    }))
    const sessions = groups.flatMap((g) =>
      [0, 1, 2].map((n) => tab(`${g.id}:${n}`, `t${n}`, g.id)),
    )
    render(
      <SessionSidebar
        {...props({
          groups,
          sessions,
          activeId: 'g0:0',
          groupActions: undefined,
        })}
      />,
    )
    expect(groupRows()).toHaveLength(15)
  })

  it('opens a workspace through onSelectGroup, else its first tab', () => {
    const p = props()
    const { rerender } = render(<SessionSidebar {...p} />)
    fireEvent.click(row(/^work,/))
    expect(p.onSelectGroup).toHaveBeenCalledWith('$3')
    expect(p.onSelect).not.toHaveBeenCalled()
    rerender(<SessionSidebar {...p} onSelectGroup={undefined} />)
    fireEvent.click(row(/^work,/))
    expect(p.onSelect).toHaveBeenCalledWith('$3:0')
  })

  it('opens nothing for a workspace without tabs and no onSelectGroup', () => {
    const p = props({
      groups: [...GROUPS, { id: 'empty', name: 'empty' }],
      onSelectGroup: undefined,
    })
    render(<SessionSidebar {...p} />)
    fireEvent.click(row(/^empty,/))
    expect(p.onSelect).not.toHaveBeenCalled()
  })

  it('indents a worktree, hidden with its checkout collapsed, the badge then for both', () => {
    const groups: SessionGroup[] = [
      { ...GROUPS[0], agentStatus: 'working' },
      { ...GROUPS[1], agentStatus: 'blocked' },
      { ...GROUPS[2], agentStatus: undefined },
    ]
    render(<SessionSidebar {...props({ groups })} />)
    expect(row(/^feat\/x,/).parentElement!.className).toContain('ml-3')
    expect(row(/^main,/)).toHaveAttribute(
      'aria-label',
      'main, 2 tabs, branch trunk, Agent working',
    )
    const chevron = screen.getByRole('button', { name: 'Worktrees of main' })
    fireEvent.click(chevron)
    expect(chevron).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('button', { name: /^feat\/x,/ })).toBeNull()
    expect(row(/^main,/)).toHaveAttribute(
      'aria-label',
      'main, 2 tabs, branch trunk, Agent blocked',
    )
    // Only a checkout with worktrees has a chevron
    expect(
      screen.queryByRole('button', { name: 'Worktrees of work' }),
    ).toBeNull()
  })

  it('marks a collapsed checkout whose hidden worktree holds the tab on screen', () => {
    render(<SessionSidebar {...props({ activeId: 'w9:1' })} />)
    expect(row(/^feat\/x,/)).toHaveAttribute('aria-current', 'true')
    expect(row(/^main,/)).not.toHaveAttribute('aria-current')
    fireEvent.click(screen.getByRole('button', { name: 'Worktrees of main' }))
    expect(row(/^main,/)).toHaveAttribute('aria-current', 'true')
    expect(row(/^work,/)).not.toHaveAttribute('aria-current')
  })

  it('ignores Blocked sessions first: workspaces still move', () => {
    const reorder = reorderOf()
    render(<SessionSidebar {...props({ reorder, sortBlockedFirst: true })} />)
    expect(row(/^main,/)).toHaveAttribute(
      'aria-keyshortcuts',
      'Alt+ArrowUp Alt+ArrowDown',
    )
    expect(screen.queryByText(/Blocked sessions first/)).toBeNull()
  })

  it('keeps the collapsed state across a layout change', () => {
    const p = props()
    const { rerender } = render(<SessionSidebar {...p} />)
    fireEvent.click(screen.getByRole('button', { name: 'Worktrees of main' }))
    rerender(<SessionSidebar {...p} layout="detailed" />)
    expect(
      screen
        .getByRole('region', { name: 'main' })
        .querySelector('button[aria-expanded]'),
    ).toHaveAttribute('aria-expanded', 'false')
    rerender(<SessionSidebar {...p} />)
    expect(
      screen.getByRole('button', { name: 'Worktrees of main' }),
    ).toHaveAttribute('aria-expanded', 'false')
  })

  it('has no filter bar, a saved filter left alone and not applied', () => {
    const p = props({ filter: 'needs-you' })
    const { rerender } = render(<SessionSidebar {...p} />)
    expect(screen.queryByRole('radiogroup')).toBeNull()
    expect(groupRows()).toHaveLength(3)
    expect(p.onFilterChange).not.toHaveBeenCalled()
    // The detailed layout still has it, on the saved filter
    rerender(<SessionSidebar {...p} layout="detailed" />)
    expect(screen.getByRole('radiogroup')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'main' })).toBeNull()
  })

  it('lists only the workspaces a search matches, worktrees held open', () => {
    const p = props()
    render(<SessionSidebar {...p} />)
    fireEvent.click(screen.getByRole('button', { name: 'Search sessions' }))
    // Collapsing is no part of a search
    fireEvent.change(screen.getByRole('searchbox'), {
      target: { value: 'edit' },
    })
    // Its checkout is not listed: a row of its own, not indented under it
    expect(groupRows().map((b) => b.getAttribute('aria-label'))).toEqual([
      'main-wt, 1 tab, branch feat/x',
    ])
    expect(row(/^main-wt,/).parentElement!.className).not.toContain('ml-3')
    // A search opens the group's first match
    fireEvent.click(row(/^main-wt,/))
    expect(p.onSelect).toHaveBeenCalledWith('w9:1')
    expect(p.onSelectGroup).not.toHaveBeenCalled()
    // ArrowDown in the box goes to the match's workspace
    fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'ArrowDown' })
    expect(row(/^main-wt,/)).toHaveFocus()
  })

  it('keeps a worktree indented while a search lists its checkout too', () => {
    localStorage.setItem(
      'termote-group-collapsed',
      JSON.stringify({ main: true }),
    )
    render(<SessionSidebar {...props()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Search sessions' }))
    fireEvent.change(screen.getByRole('searchbox'), {
      target: { value: 'main' },
    })
    // Collapsed or not, a search shows the worktree; toggling would change
    // the saved state without showing it
    expect(row(/^feat\/x,/).parentElement!.className).toContain('ml-3')
    const chevron = screen.getByRole('button', { name: 'Worktrees of main' })
    expect(chevron).toHaveAttribute('aria-expanded', 'true')
    expect(chevron).toBeDisabled()
  })

  it('says so when nothing matches', () => {
    const onFilterChange = vi.fn()
    render(
      <SessionSidebar {...props({ filter: 'needs-you', onFilterChange })} />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Search sessions' }))
    fireEvent.change(screen.getByRole('searchbox'), {
      target: { value: 'zzz' },
    })
    expect(screen.getByText('No sessions match')).toBeInTheDocument()
    // Show all clears the search and leaves the saved filter alone
    fireEvent.click(screen.getByRole('button', { name: 'Show all' }))
    expect(groupRows()).toHaveLength(3)
    expect(onFilterChange).not.toHaveBeenCalled()
  })

  it('moves a workspace with Alt+Up/Down, focus following it', () => {
    const r = reorderOf()
    const p = props({ reorder: r })
    const { rerender } = render(<SessionSidebar {...p} />)
    const work = row(/^work,/)
    expect(work).toHaveAttribute(
      'aria-keyshortcuts',
      'Alt+ArrowUp Alt+ArrowDown',
    )
    work.focus()
    // Not Alt, or not an arrow: nothing
    fireEvent.keyDown(work, { key: 'ArrowUp' })
    fireEvent.keyDown(work, { key: 'Enter', altKey: true })
    // The last one: down goes nowhere
    fireEvent.keyDown(work, { key: 'ArrowDown', altKey: true })
    expect(r.onMoveGroup).not.toHaveBeenCalled()
    fireEvent.keyDown(work, { key: 'ArrowUp', altKey: true })
    expect(r.onMoveGroup).toHaveBeenCalledWith('$3', 0)
    // The move comes back as a new snapshot, in the new order: focus goes
    // back to work
    act(() => (document.activeElement as HTMLElement).blur())
    rerender(
      <SessionSidebar
        {...p}
        sessions={[...TABS]}
        groups={[GROUPS[2], GROUPS[0], GROUPS[1]]}
      />,
    )
    expect(row(/^work,/)).toHaveFocus()
    // A linked worktree does not move on its own
    expect(row(/^feat\/x,/)).not.toHaveAttribute('aria-keyshortcuts')
    fireEvent.keyDown(row(/^feat\/x,/), { key: 'ArrowUp', altKey: true })
    expect(r.onMoveGroup).toHaveBeenCalledTimes(1)
  })

  it('moves a workspace by dragging its row', () => {
    const r = reorderOf()
    render(<SessionSidebar {...props({ reorder: r })} />)
    const wrapper = (name: RegExp) =>
      row(name).parentElement!.parentElement as HTMLElement
    const dt = () => ({ setData: vi.fn(), effectAllowed: '', dropEffect: '' })
    const dragAt = (
      type: 'dragOver' | 'drop',
      el: HTMLElement,
      clientY: number,
    ) => {
      const ev = createEvent[type](el, { dataTransfer: dt() })
      Object.defineProperty(ev, 'clientY', { value: clientY })
      fireEvent(el, ev)
    }
    fireEvent.dragStart(wrapper(/^work,/), { dataTransfer: dt() })
    dragAt('dragOver', wrapper(/^main,/), 0)
    expect(
      wrapper(/^main,/).querySelector(':scope > .bg-accent'),
    ).not.toBeNull()
    dragAt('drop', wrapper(/^main,/), 0)
    expect(r.onMoveGroup).toHaveBeenCalledWith('$3', 0)
    // After main: the line is drawn after its worktree
    fireEvent.dragStart(wrapper(/^work,/), { dataTransfer: dt() })
    dragAt('dragOver', wrapper(/^main,/), 5)
    expect(
      wrapper(/^feat\/x,/).querySelector(':scope > .bg-accent'),
    ).not.toBeNull()
  })

  it('renames a workspace on double click, where it can', async () => {
    const onRename = vi.fn(async () => {})
    render(
      <SessionSidebar
        {...props({ groupActions: { ...groupActions, onRename } })}
      />,
    )
    // A worktree here cannot be renamed
    fireEvent.doubleClick(row(/^feat\/x,/))
    expect(screen.queryByRole('textbox')).toBeNull()
    fireEvent.doubleClick(row(/^work,/))
    const field = screen.getByRole('textbox', {
      name: 'New name for workspace work',
    })
    fireEvent.change(field, { target: { value: 'web' } })
    await act(async () => {
      fireEvent.submit(field.closest('form')!)
    })
    expect(onRename).toHaveBeenCalledWith('$3', 'web')
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  it('offers the workspace menu on its row, named by id without a name', () => {
    render(
      <SessionSidebar
        {...props({ groups: [...GROUPS, { id: 'nameless', name: '' }] })}
      />,
    )
    expect(
      screen.getByRole('button', { name: 'Actions for workspace nameless' }),
    ).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Actions for workspace work' }),
    )
    fireEvent.click(screen.getByRole('menuitem', { name: 'Close' }))
    expect(groupActions.onClose).toHaveBeenCalledWith('$3')
  })

  it('opens the workspace menu on a right click or Shift+F10 on its row', () => {
    const close = vi.fn()
    const reorder = reorderOf()
    const p = props({
      groupActions: { ...groupActions, onClose: close },
      reorder,
    })
    render(<SessionSidebar {...p} />)
    expect(
      fireEvent.contextMenu(row(/^work,/), { clientX: 5, clientY: 9 }),
    ).toBe(false)
    expect(
      screen.getByRole('menu', { name: 'Actions for workspace work' }),
    ).toBeInTheDocument()
    // Not selecting the workspace
    expect(p.onSelectGroup).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Close' }))
    expect(close).toHaveBeenCalledWith('$3')
    fireEvent.keyDown(row(/^main,/), { key: 'F10', shiftKey: true })
    expect(screen.getByRole('menuitem', { name: 'Rename' })).toHaveFocus()
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(row(/^main,/)).toHaveFocus()
    // Alt+Arrow still moves it, opening no menu
    fireEvent.keyDown(row(/^work,/), { key: 'ArrowUp', altKey: true })
    expect(reorder.onMoveGroup).toHaveBeenCalled()
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('names the right click menu by id without a name, closing it with its workspace', () => {
    const p = props({ groups: [...GROUPS, { id: 'nameless', name: '' }] })
    const { rerender } = render(<SessionSidebar {...p} />)
    fireEvent.contextMenu(row(/^nameless,/))
    expect(
      screen.getByRole('menu', { name: 'Actions for workspace nameless' }),
    ).toBeInTheDocument()
    // The workspace closed elsewhere: its menu goes with it
    rerender(<SessionSidebar {...p} groups={GROUPS} />)
    expect(screen.queryByRole('menu')).toBeNull()
    // Back with the same id: the menu stays closed
    rerender(<SessionSidebar {...p} />)
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('draws a row for the single tmux session, groups unmanaged', () => {
    render(
      <SessionSidebar
        {...props({
          groups: [{ id: 'main', name: 'main' }],
          sessions: [tab('1', 'shell', 'main'), tab('2', 'logs', 'main')],
          groupActions: undefined,
        })}
      />,
    )
    expect(groupRows().map((b) => b.getAttribute('aria-label'))).toEqual([
      'main, 2 tabs',
    ])
    expect(screen.queryByRole('button', { name: /^Actions for/ })).toBeNull()
  })

  it('keeps the flat list before any group is known', () => {
    render(
      <SessionSidebar
        {...props({ groups: [], sessions: SESSIONS, activeId: '1' })}
      />,
    )
    expect(screen.getByText('Shell')).toBeInTheDocument()
  })

  it('shows the add form only when the rail asked for it', () => {
    const p = props({ onToggleCollapse: vi.fn() })
    const { rerender } = render(<SessionSidebar {...p} isCollapsed />)
    // The rail is the same in both layouts: tabs by icon
    expect(screen.queryByRole('button', { name: /, \d+ tabs?/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Add new session' }))
    rerender(<SessionSidebar {...p} />)
    expect(screen.getByPlaceholderText('Session name')).toBeInTheDocument()
  })

  it('lists the agents under the workspaces, only in the expanded compact sidebar', () => {
    const sessions = TABS.map((t) =>
      t.id === '$3:0'
        ? {
            ...t,
            panes: [
              {
                id: 'p1',
                label: 'claude',
                hasAgent: true,
                agentStatus: 'blocked' as const,
              },
            ],
          }
        : t,
    )
    const onOpenAgent = vi.fn()
    const p = props({
      sessions,
      onOpenAgent,
      activePaneId: 'p1',
      clockOffset: 0,
    })
    const { rerender } = render(<SessionSidebar {...p} />)
    const agents = screen.getByRole('region', { name: 'Running agents' })
    fireEvent.click(within(agents).getByRole('button', { name: /work/ }))
    expect(onOpenAgent).toHaveBeenCalledWith(sessions[3], sessions[3].panes![0])
    expect(
      within(agents).getByRole('button', { name: /work/ }),
    ).toHaveAttribute('aria-current', 'true')
    // Not in the detailed layout, the rail or a phone's sheet
    for (const over of [
      { layout: 'detailed' as const },
      { isCollapsed: true },
      { isMobile: true },
      { onOpenAgent: undefined },
    ]) {
      rerender(<SessionSidebar {...p} {...over} />)
      expect(
        screen.queryByRole('region', { name: 'Running agents' }),
      ).toBeNull()
    }
  })

  it('leaves a phone’s sheet as it is', () => {
    render(<SessionSidebar {...props({ isMobile: true })} />)
    expect(screen.queryByRole('button', { name: /, \d+ tabs?/ })).toBeNull()
    expect(screen.getByRole('region', { name: 'main' })).toBeInTheDocument()
    expect(screen.getByRole('radiogroup')).toBeInTheDocument()
  })
})

describe('SessionSidebar — hidden workspaces', () => {
  const tab = (
    id: string,
    name: string,
    groupId: string,
    over: Partial<Session> = {},
  ): Session => ({
    id,
    key: `@${id}`,
    name,
    icon: '💻',
    description: '',
    groupId,
    ...over,
  })
  // In the server's order: alpha, secret (hidden), beta
  const GROUPS: SessionGroup[] = [
    { id: 'a', name: 'alpha' },
    { id: 'h', name: 'secret', agentStatus: 'blocked' },
    { id: 'b', name: 'beta' },
  ]
  const agentPane = {
    id: 'p1',
    label: 'claude',
    hasAgent: true,
    agentStatus: 'blocked' as const,
  }
  const TABS = [
    tab('a:1', 'one', 'a'),
    tab('h:1', 'hush', 'h', {
      hasAgent: true,
      agentStatus: 'blocked',
      panes: [agentPane],
    }),
    tab('b:1', 'two', 'b'),
  ]
  const hideOf = (over = {}) => ({
    kind: 'workspace' as const,
    hiddenIds: new Set(['h']) as ReadonlySet<string>,
    revealed: false,
    onHide: vi.fn(),
    onUnhide: vi.fn(),
    onReveal: vi.fn(),
    onRehide: vi.fn(),
    ...over,
  })
  const reorderOf = () => ({
    tabs: true,
    groups: true,
    moving: false,
    onMoveTab: vi.fn(),
    onMoveGroup: vi.fn(),
  })
  const groupActions = {
    kind: 'workspace' as const,
    onNew: vi.fn(),
    onRename: vi.fn(async () => {}),
    onClose: vi.fn(),
    canRename: () => true,
  }
  const props = (over: Partial<Parameters<typeof SessionSidebar>[0]> = {}) => ({
    sessions: TABS,
    groups: GROUPS,
    activeId: 'a:1',
    onSelect: vi.fn(),
    groupActions,
    hideActions: hideOf(),
    ...over,
  })
  const openMenu = (name: string, noun = 'workspace') =>
    fireEvent.click(
      screen.getByRole('button', { name: `Actions for ${noun} ${name}` }),
    )

  beforeEach(() => localStorage.clear())

  it('leaves a hidden workspace and its tabs out, and says how many', () => {
    const hide = hideOf()
    render(<SessionSidebar {...props({ hideActions: hide })} />)
    expect(screen.getByRole('region', { name: 'alpha' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'secret' })).toBeNull()
    expect(screen.queryByText('hush')).toBeNull()
    expect(screen.getByText('1 hidden')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Show' }))
    expect(hide.onReveal).toHaveBeenCalled()
  })

  it('shows nothing about hiding when none is hidden', () => {
    render(
      <SessionSidebar
        {...props({ hideActions: hideOf({ hiddenIds: new Set() }) })}
      />,
    )
    expect(screen.getByRole('region', { name: 'secret' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Show' })).toBeNull()
    openMenu('secret')
    expect(screen.getByRole('menuitem', { name: 'Hide' })).toBeInTheDocument()
  })

  it('hides a workspace from its menu', () => {
    const hide = hideOf()
    render(<SessionSidebar {...props({ hideActions: hide })} />)
    openMenu('alpha')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Hide' }))
    expect(hide.onHide).toHaveBeenCalledWith(GROUPS[0])
  })

  it('offers Hide on a view-only device, with no other action', () => {
    render(
      <SessionSidebar
        {...props({
          groupActions: undefined,
          hideActions: hideOf({ kind: 'tmux' }),
        })}
      />,
    )
    openMenu('alpha', 'tmux session')
    expect(screen.getAllByRole('menuitem').map((m) => m.textContent)).toEqual([
      'Hide',
    ])
  })

  it('names the menu after a workspace without a kind', () => {
    const { kind: _, ...noKind } = hideOf()
    render(
      <SessionSidebar
        {...props({
          groupActions: undefined,
          hideActions: noKind as ReturnType<typeof hideOf>,
        })}
      />,
    )
    openMenu('alpha')
  })

  it('steps a move over a hidden workspace, in the server order', () => {
    const r = reorderOf()
    render(<SessionSidebar {...props({ reorder: r })} />)
    openMenu('alpha')
    expect(screen.getByRole('menuitem', { name: 'Move up' })).toBeDisabled()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Move down' }))
    // Past beta: secret keeps its place before it
    expect(r.onMoveGroup).toHaveBeenCalledWith('a', 2)
    openMenu('beta')
    expect(screen.getByRole('menuitem', { name: 'Move down' })).toBeDisabled()
    fireEvent.click(screen.getByRole('menuitem', { name: 'Move up' }))
    expect(r.onMoveGroup).toHaveBeenLastCalledWith('b', 0)
  })

  it('shows the hidden ones for a while, marked, with Unhide', () => {
    const hide = hideOf({ revealed: true })
    render(<SessionSidebar {...props({ hideActions: hide })} />)
    const secret = screen.getByRole('region', { name: 'secret' })
    expect(within(secret).getByRole('img', { name: 'Hidden' })).toBeTruthy()
    expect(
      within(screen.getByRole('region', { name: 'alpha' })).queryByRole('img', {
        name: 'Hidden',
      }),
    ).toBeNull()
    expect(screen.getByText('Showing 1 hidden')).toBeInTheDocument()
    openMenu('secret')
    fireEvent.click(screen.getByRole('menuitem', { name: 'Unhide' }))
    expect(hide.onUnhide).toHaveBeenCalledWith(GROUPS[1])
    fireEvent.click(screen.getByRole('button', { name: 'Hide again' }))
    expect(hide.onRehide).toHaveBeenCalled()
  })

  it('counts and filters only the agents on screen', () => {
    render(
      <SessionSidebar {...props({ filter: 'all', onFilterChange: vi.fn() })} />,
    )
    // The only agent is hidden: there is nothing to filter by
    expect(screen.queryByRole('radiogroup')).toBeNull()
  })

  it('compact: leaves the workspace and its agents out', () => {
    const r = reorderOf()
    const { rerender } = render(
      <SessionSidebar
        {...props({
          layout: 'compact',
          onSelectGroup: vi.fn(),
          onOpenAgent: vi.fn(),
          reorder: r,
        })}
      />,
    )
    const rows = () =>
      screen
        .getAllByRole('button', { name: /, \d+ tabs?/ })
        .map((b) => b.getAttribute('aria-label'))
    expect(rows()).toEqual(['alpha, 1 tab', 'beta, 1 tab'])
    expect(screen.queryByRole('region', { name: 'Running agents' })).toBeNull()
    // Alt+ArrowDown steps over it as the menu does
    fireEvent.keyDown(screen.getByRole('button', { name: 'alpha, 1 tab' }), {
      key: 'ArrowDown',
      altKey: true,
    })
    expect(r.onMoveGroup).toHaveBeenCalledWith('a', 2)
    fireEvent.keyDown(screen.getByRole('button', { name: 'beta, 1 tab' }), {
      key: 'ArrowDown',
      altKey: true,
    })
    expect(r.onMoveGroup).toHaveBeenCalledTimes(1)
    rerender(
      <SessionSidebar
        {...props({
          layout: 'compact',
          onSelectGroup: vi.fn(),
          onOpenAgent: vi.fn(),
          hideActions: hideOf({ revealed: true }),
        })}
      />,
    )
    expect(rows()[1]).toMatch(/^secret, Hidden, 1 tab, /)
    expect(
      screen.getByRole('region', { name: 'Running agents' }),
    ).toBeInTheDocument()
  })

  it('collapsed rail and phone sheet leave it out too', () => {
    const { unmount } = render(
      <SessionSidebar {...props({ isCollapsed: true })} />,
    )
    expect(screen.queryByRole('region', { name: 'secret' })).toBeNull()
    expect(screen.getByRole('region', { name: 'alpha' })).toBeInTheDocument()
    unmount()
    render(<SessionSidebar {...props({ isMobile: true, isOpen: true })} />)
    expect(screen.queryByRole('region', { name: 'secret' })).toBeNull()
    expect(screen.getByText('1 hidden')).toBeInTheDocument()
  })
})
