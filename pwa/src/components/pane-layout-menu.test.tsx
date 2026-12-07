import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { PaneLayoutMenu, paneLayoutMessage } from './pane-layout-menu'

function show(over: Partial<Parameters<typeof PaneLayoutMenu>[0]> = {}) {
  const p = {
    layout: true,
    desktop: true,
    arrange: true,
    canSwapNext: true,
    canClose: true,
    onSplit: vi.fn(),
    onZoom: vi.fn(),
    onSwapNext: vi.fn(),
    onResize: vi.fn(),
    onClose: vi.fn(),
    ...over,
  }
  render(<PaneLayoutMenu {...p} />)
  fireEvent.click(screen.getByRole('button', { name: 'Pane' }))
  return p
}

const item = (name: string) => screen.getByRole('menuitem', { name })

describe('PaneLayoutMenu', () => {
  it('opens to the left of its button when asked (the right bar)', () => {
    show({ side: 'left' })
    expect(screen.getByRole('menu')).toHaveClass('right-full')
  })

  it('runs each action on the pane', () => {
    const p = show()
    fireEvent.click(item('Split right'))
    expect(p.onSplit).toHaveBeenLastCalledWith('right')
    fireEvent.click(screen.getByRole('button', { name: 'Pane' }))
    fireEvent.click(item('Split down'))
    expect(p.onSplit).toHaveBeenLastCalledWith('down')
    fireEvent.click(screen.getByRole('button', { name: 'Pane' }))
    fireEvent.click(item('Zoom'))
    expect(p.onZoom).toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Pane' }))
    fireEvent.click(item('Swap with next pane'))
    expect(p.onSwapNext).toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Pane' }))
    fireEvent.click(item('Close pane'))
    expect(p.onClose).toHaveBeenCalled()
  })

  it('resizes on a desktop, the menu staying open', () => {
    const p = show()
    for (const d of ['left', 'right', 'up', 'down'] as const) {
      fireEvent.click(item(`Resize ${d}`))
      expect(p.onResize).toHaveBeenLastCalledWith(d)
    }
    expect(screen.getByRole('menu')).toBeInTheDocument()
  })

  it('offers Rename pane first when the pane can be named', () => {
    const p = show({ onRename: vi.fn() })
    expect(screen.getAllByRole('menuitem')[0]).toHaveTextContent('Rename pane')
    fireEvent.click(item('Rename pane'))
    expect(p.onRename).toHaveBeenCalled()
  })

  it('offers only Rename pane without the layout actions', () => {
    show({ layout: false, onRename: vi.fn() })
    expect(screen.getAllByRole('menuitem').map((m) => m.textContent)).toEqual([
      'Rename pane',
    ])
  })

  it('offers no Rename pane where panes cannot be named', () => {
    show()
    expect(screen.queryByRole('menuitem', { name: 'Rename pane' })).toBeNull()
  })

  it('offers no resize on a phone, no swap without a next pane, no close of the last pane', () => {
    const p = show({ desktop: false, canSwapNext: false, canClose: false })
    expect(screen.queryByRole('menuitem', { name: /Resize/ })).toBeNull()
    expect(screen.queryByRole('menuitem', { name: 'Close pane' })).toBeNull()
    expect(item('Swap with next pane')).toBeDisabled()
    fireEvent.click(item('Swap with next pane'))
    expect(p.onSwapNext).not.toHaveBeenCalled()
  })

  it('offers rename, split and close alone where the backend cannot arrange', () => {
    show({ arrange: false, onRename: vi.fn() })
    expect(screen.getAllByRole('menuitem').map((m) => m.textContent)).toEqual([
      'Rename pane',
      'Split right',
      'Split down',
      'Close pane',
    ])
  })

  it('offers split and close alone where the page shows one pane (Herdr)', () => {
    show({ arrange: false })
    expect(item('Split right')).toBeInTheDocument()
    expect(item('Split down')).toBeInTheDocument()
    expect(item('Close pane')).toBeInTheDocument()
    for (const name of [/Zoom/, /Swap/, /Resize/])
      expect(screen.queryByRole('menuitem', { name })).toBeNull()
  })
})

describe('paneLayoutMessage', () => {
  const en = tFor('en')
  it('words each code the server refuses with', () => {
    const err = (code: string) => new RequestError(400, code, code)
    expect(paneLayoutMessage(err('unknown_pane'), en)).toBe('The pane is gone')
    expect(paneLayoutMessage(err('no_neighbor'), en)).toBe(
      'No pane on that side',
    )
    expect(paneLayoutMessage(err('no_room'), en)).toBe(
      'No room for another pane',
    )
    expect(paneLayoutMessage(err('busy'), en)).toBe('Busy, try again')
    expect(paneLayoutMessage(err('unsupported'), en)).toBe(
      'Not supported for this pane',
    )
    expect(paneLayoutMessage(err('view_only'), en)).toBe(
      'This device is view-only',
    )
    expect(paneLayoutMessage(err('invalid_mode'), en)).toBe(
      'Could not change the panes',
    )
    expect(paneLayoutMessage(new Error('offline'), en)).toBe(
      'Could not change the panes',
    )
  })
})
