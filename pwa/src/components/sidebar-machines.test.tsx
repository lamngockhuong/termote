import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { MachineInfo } from '../hooks/use-mux-api'
import type { LatestRelease } from '../hooks/use-update-check'
import {
  busyCount,
  MachineListHeading,
  SidebarMachines,
} from './sidebar-machines'

const BOX: MachineInfo = {
  id: '0123456789abcdef',
  label: 'Box',
  status: 'online',
  groups: [
    {
      id: 'g',
      name: 'api',
      tabs: [
        {
          id: 't',
          name: 'build',
          panes: [
            {
              id: 'p1',
              name: 'tests',
              agent: { name: 'claude', status: 'blocked' },
            },
            { id: 'p2', agent: { name: 'codex', status: 'working' } },
            { id: 'p3', agent: { name: 'claude', status: 'idle' } },
            { id: 'p4', agent: { name: 'x', status: 'unknown' } },
            { id: 'p5' },
          ],
        },
      ],
    },
  ],
}

let mockLatest: LatestRelease | null = null
vi.mock('../hooks/use-update-check', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-update-check')>()),
  useUpdateCheck: () => ({ latest: mockLatest }),
}))

describe('SidebarMachines', () => {
  beforeEach(() => {
    mockLatest = null
  })

  it('shows nothing without a machine', () => {
    const { container } = render(
      <SidebarMachines machines={[]} current="" onSelect={vi.fn()} />,
    )
    expect(container).toBeEmptyDOMElement()
  })

  it('says how to enable the open machine once disabled, without Retry', () => {
    render(
      <SidebarMachines
        machines={[{ id: BOX.id, label: 'Box', status: 'disabled' }]}
        current={BOX.id}
        onSelect={vi.fn()}
        onRetry={vi.fn()}
      />,
    )
    expect(screen.getByText(/termote machine enable/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Try connecting/ })).toBeNull()
  })

  it('lists this machine first, then each with its status and busy agents', () => {
    const onSelect = vi.fn()
    render(
      <SidebarMachines
        machines={[
          BOX,
          { id: '1123456789abcdef', label: 'Pi', status: 'unauthorized' },
        ]}
        current={BOX.id}
        onSelect={onSelect}
      />,
    )
    const local = screen.getByRole('button', { name: 'This machine' })
    expect(local).not.toHaveAttribute('aria-current')
    const box = screen.getByRole('button', { name: /^Box/ })
    expect(box).toHaveAttribute('aria-current', 'true')
    expect(box).toHaveTextContent('2')
    expect(screen.getByRole('img', { name: 'Online' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Key refused' })).toBeInTheDocument()
    fireEvent.click(local)
    expect(onSelect).toHaveBeenCalledWith('')
    fireEvent.click(screen.getByRole('button', { name: /^Pi/ }))
    expect(onSelect).toHaveBeenCalledWith('1123456789abcdef')
  })

  it('lists no agents, and says what to do about a broken machine', () => {
    render(
      <SidebarMachines
        machines={[
          BOX,
          { id: '1123456789abcdef', label: 'Pi', status: 'hostkey' },
          { id: '3123456789abcdef', label: 'New', status: 'later' as never },
        ]}
        current=""
        onSelect={vi.fn()}
      />,
    )
    // The open machine's agents are in the Agents list, not here
    expect(screen.queryByText('tests')).not.toBeInTheDocument()
    // Only Machines itself folds: a machine sits level with This machine
    expect(
      screen
        .getAllByRole('button')
        .filter((b) => b.hasAttribute('aria-expanded')),
    ).toHaveLength(1)
    expect(
      screen.getByText(
        'Host key changed. Check it with: termote machine status',
      ),
    ).toBeInTheDocument()
    // A status this version does not know reads as offline
    expect(screen.getAllByRole('img', { name: 'Offline' })).toHaveLength(1)
    expect(
      screen.getByText('Offline. Check it with: termote machine status'),
    ).toBeInTheDocument()
    expect(screen.getAllByText(/termote machine status/)).toHaveLength(2)
    fireEvent.click(screen.getByRole('button', { name: /^Machines/ }))
    expect(
      screen.queryByRole('button', { name: 'This machine' }),
    ).not.toBeInTheDocument()
  })

  it('retries a machine that failed, one try at a time', async () => {
    let done: () => void = () => {}
    const onRetry = vi.fn(() => new Promise<void>((r) => (done = r)))
    const machines: MachineInfo[] = [
      BOX,
      { id: '1123456789abcdef', label: 'Pi', status: 'offline' },
    ]
    const { rerender } = render(
      <SidebarMachines machines={machines} current="" onSelect={vi.fn()} />,
    )
    // Without onRetry (view-only), no button
    expect(screen.queryByRole('button', { name: /again now/ })).toBeNull()
    rerender(
      <SidebarMachines
        machines={machines}
        current=""
        onSelect={vi.fn()}
        onRetry={onRetry}
      />,
    )
    // An online machine has none
    expect(
      screen.queryByRole('button', { name: 'Try connecting to Box again now' }),
    ).toBeNull()
    const button = screen.getByRole('button', {
      name: 'Try connecting to Pi again now',
    })
    expect(button).toHaveTextContent('Retry')
    fireEvent.click(button)
    expect(onRetry).toHaveBeenCalledWith('1123456789abcdef')
    expect(button).toBeDisabled()
    expect(button).toHaveAttribute('aria-busy', 'true')
    expect(button).toHaveTextContent('Retrying…')
    // A second click while it runs asks nothing more (disabled)
    fireEvent.click(button)
    expect(onRetry).toHaveBeenCalledTimes(1)
    await act(async () => done())
    expect(button).toBeEnabled()
    expect(button).toHaveTextContent('Retry')
  })

  it('opens another machine in a new window, never the one open', () => {
    const onSelect = vi.fn()
    const onOpenWindow = vi.fn()
    render(
      <SidebarMachines
        machines={[BOX]}
        current={BOX.id}
        onSelect={onSelect}
        onOpenWindow={onOpenWindow}
      />,
    )
    // The open machine has no menu: it is already on screen
    const box = screen.getByRole('button', { name: /^Box/ })
    expect(box).not.toHaveAttribute('aria-haspopup')
    expect(fireEvent.contextMenu(box)).toBe(true)
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    // A right click opens the menu of another
    const local = screen.getByRole('button', { name: 'This machine' })
    expect(local).toHaveAttribute('aria-haspopup', 'menu')
    expect(fireEvent.contextMenu(local, { clientX: 20, clientY: 30 })).toBe(
      false,
    )
    expect(
      screen.getByRole('menu', { name: 'Actions for This machine' }),
    ).toBeInTheDocument()
    const item = screen.getByRole('menuitem', { name: 'Open in new window' })
    expect(item).toHaveAttribute('title', 'Shift: a popup')
    fireEvent.click(item, { shiftKey: true })
    expect(onOpenWindow).toHaveBeenLastCalledWith('', { shiftKey: true })
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    // Shift+F10 and the menu key open it too, its item focused
    fireEvent.keyDown(local, { key: 'F10', shiftKey: true })
    expect(
      screen.getByRole('menuitem', { name: 'Open in new window' }),
    ).toHaveFocus()
    fireEvent.click(
      screen.getByRole('menuitem', { name: 'Open in new window' }),
    )
    expect(onOpenWindow).toHaveBeenLastCalledWith('', { shiftKey: false })
    fireEvent.keyDown(local, { key: 'ContextMenu' })
    expect(screen.getByRole('menu')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    // F10 alone, or another key, opens nothing
    fireEvent.keyDown(local, { key: 'F10' })
    fireEvent.keyDown(local, { key: 'a' })
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    // Ctrl/Cmd+Click and a middle click on the row open a window too
    fireEvent.click(local, { ctrlKey: true })
    fireEvent.click(local, { metaKey: true, shiftKey: true })
    expect(onOpenWindow).toHaveBeenLastCalledWith('', { shiftKey: true })
    expect(fireEvent.mouseDown(local, { button: 1 })).toBe(false)
    fireEvent(local, new MouseEvent('auxclick', { bubbles: true, button: 1 }))
    expect(onOpenWindow).toHaveBeenCalledTimes(5)
    // A right click is not a middle click
    fireEvent(local, new MouseEvent('auxclick', { bubbles: true, button: 2 }))
    expect(onOpenWindow).toHaveBeenCalledTimes(5)
    expect(onSelect).not.toHaveBeenCalled()
    fireEvent.click(local)
    expect(onSelect).toHaveBeenCalledWith('')
  })

  it('keeps the browser menu, and switches, without new windows', () => {
    const onSelect = vi.fn()
    render(<SidebarMachines machines={[BOX]} current="" onSelect={onSelect} />)
    const box = screen.getByRole('button', { name: /^Box/ })
    expect(box).not.toHaveAttribute('aria-haspopup')
    expect(fireEvent.contextMenu(box)).toBe(true)
    fireEvent.keyDown(box, { key: 'F10', shiftKey: true })
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(fireEvent.mouseDown(box, { button: 1 })).toBe(true)
    fireEvent(box, new MouseEvent('auxclick', { bubbles: true, button: 1 }))
    expect(onSelect).not.toHaveBeenCalled()
    fireEvent.click(box, { ctrlKey: true })
    expect(onSelect).toHaveBeenCalledWith(BOX.id)
  })

  it('counts the agents that need the user or work', () => {
    expect(busyCount(BOX)).toBe(2)
    expect(busyCount({ ...BOX, groups: undefined })).toBe(0)
  })

  describe('update badge', () => {
    const PI: MachineInfo = {
      id: '1123456789abcdef',
      label: 'Pi',
      status: 'online',
      version: '2.40.0',
    }
    const latest = (version: string): LatestRelease => ({
      version,
      url: '',
      checkedAt: Date.now(),
    })

    it('badges a machine behind the newest release, and opens its Updates', () => {
      mockLatest = latest('2.41.0')
      const onOpenUpdates = vi.fn()
      const onSelect = vi.fn()
      render(
        <SidebarMachines
          machines={[PI, { ...PI, id: '2123456789abcdef', label: 'Box' }]}
          current=""
          onSelect={onSelect}
          onOpenUpdates={onOpenUpdates}
        />,
      )
      const badges = screen.getAllByTestId('machine-update-badge')
      expect(badges).toHaveLength(2)
      expect(badges[0]).toHaveAccessibleName(
        'Pi runs v2.40.0; v2.41.0 is available. Open Settings > About on it',
      )
      fireEvent.click(badges[0])
      expect(onOpenUpdates).toHaveBeenCalledWith(PI.id)
      // Its own button, not the row's
      expect(onSelect).not.toHaveBeenCalled()
    })

    it.each([
      ['on the newest release', { ...PI, version: '2.41.0' }, '2.41.0'],
      [
        'without a version (offline, an older server)',
        { ...PI, version: undefined },
        '2.41.0',
      ],
      ['without a known latest', PI, null],
    ] as const)('no badge %s', (_, m, newest) => {
      mockLatest = newest ? latest(newest) : null
      render(
        <SidebarMachines
          machines={[m]}
          current=""
          onSelect={vi.fn()}
          onOpenUpdates={vi.fn()}
        />,
      )
      expect(screen.queryByTestId('machine-update-badge')).toBeNull()
    })

    it('no badge without a way to open Updates', () => {
      mockLatest = latest('2.41.0')
      render(<SidebarMachines machines={[PI]} current="" onSelect={vi.fn()} />)
      expect(screen.queryByTestId('machine-update-badge')).toBeNull()
    })
  })
})

describe('MachineListHeading', () => {
  it('names the machine whose list follows', () => {
    const { rerender } = render(
      <MachineListHeading machines={[BOX]} current="" />,
    )
    expect(
      screen.getByRole('heading', { name: 'On This machine' }),
    ).toBeInTheDocument()
    rerender(<MachineListHeading machines={[BOX]} current={BOX.id} />)
    expect(screen.getByRole('heading', { name: 'On Box' })).toBeInTheDocument()
  })

  it('shows nothing without a machine, or before the open one is listed', () => {
    const { container, rerender } = render(
      <MachineListHeading machines={[]} current="" />,
    )
    expect(container).toBeEmptyDOMElement()
    rerender(<MachineListHeading machines={[BOX]} current="ffffffffffffffff" />)
    expect(container).toBeEmptyDOMElement()
  })
})
