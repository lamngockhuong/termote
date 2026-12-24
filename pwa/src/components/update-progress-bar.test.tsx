import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { DesktopUpdate } from '../hooks/use-desktop-update-status'
import type { DesktopUpdateStatus } from '../utils/desktop-update'
import { UpdateProgressBar } from './update-progress-bar'

function update(status: DesktopUpdateStatus): DesktopUpdate {
  return {
    status,
    kick: vi.fn(),
    restart: vi.fn(async () => {}),
    cancel: vi.fn(async () => {}),
  }
}

describe('UpdateProgressBar', () => {
  it('shows nothing while no update shows', () => {
    for (const state of ['idle', 'confirming'] as const) {
      const { container } = render(
        <UpdateProgressBar variant="full" update={update({ state })} />,
      )
      expect(container).toBeEmptyDOMElement()
    }
  })

  it("shows the app's download with its percentage, and cancels it", () => {
    const u = update({ state: 'app', to: '2.46.0', done: 57, total: 100 })
    render(<UpdateProgressBar variant="full" update={u} />)
    expect(screen.getByText('Downloading v2.46.0')).toBeInTheDocument()
    expect(screen.getByText('57%')).toBeInTheDocument()
    const bar = screen.getByRole('progressbar')
    expect(bar).toHaveAttribute('aria-valuenow', '57')
    expect(bar).toHaveAttribute('aria-valuemax', '100')
    fireEvent.click(screen.getByRole('button', { name: 'Cancel the download' }))
    expect(u.cancel).toHaveBeenCalled()
  })

  it('shows an unknown size and the server part without a percentage', () => {
    const { unmount } = render(
      <UpdateProgressBar
        variant="full"
        update={update({ state: 'app', to: '2.46.0', done: 5, total: -1 })}
      />,
    )
    expect(screen.getByRole('progressbar')).not.toHaveAttribute('aria-valuenow')
    expect(screen.queryByText(/%$/)).toBeNull()
    unmount()
    const u = update({ state: 'server' })
    render(<UpdateProgressBar variant="full" update={u} />)
    expect(screen.getByText('Updating the server')).toBeInTheDocument()
    expect(screen.getByRole('progressbar')).not.toHaveAttribute('aria-valuenow')
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(u.cancel).toHaveBeenCalled()
  })

  // Only while the server's Termote tells its download: an older one, and
  // the steps around the download, keep the bar pulsing
  it("shows the server's download with its percentage", () => {
    const u = update({ state: 'server', done: 42, total: 100 })
    const { rerender } = render(<UpdateProgressBar variant="full" update={u} />)
    expect(screen.getByText('Updating the server')).toBeInTheDocument()
    expect(screen.getByText('42%')).toBeInTheDocument()
    expect(screen.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '42',
    )
    // The app leaves a done of 0 out
    rerender(
      <UpdateProgressBar
        variant="full"
        update={update({ state: 'server', total: 100 })}
      />,
    )
    expect(screen.getByText('0%')).toBeInTheDocument()
    rerender(
      <UpdateProgressBar variant="full" update={update({ state: 'server' })} />,
    )
    expect(screen.queryByText(/%$/)).toBeNull()
    expect(screen.getByRole('progressbar')).not.toHaveAttribute('aria-valuenow')
    rerender(<UpdateProgressBar variant="rail" update={u} />)
    expect(screen.getByTestId('update-progress-chip')).toHaveAccessibleName(
      'Update: Updating the server 42%',
    )
    // Numbers in a step without a download show nothing
    rerender(
      <UpdateProgressBar
        variant="full"
        update={update({ state: 'restarting', done: 42, total: 100 })}
      />,
    )
    expect(screen.queryByText(/%$/)).toBeNull()
  })

  it('offers the restart once ready, and hides it', async () => {
    const u = update({ state: 'ready', to: '2.46.0' })
    render(<UpdateProgressBar variant="full" update={u} />)
    expect(screen.getByText('v2.46.0 is ready')).toBeInTheDocument()
    expect(
      screen.getByText('Or it installs when you quit Termote'),
    ).toBeInTheDocument()
    expect(screen.queryByRole('progressbar')).toBeNull()
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Restart' })),
    )
    expect(u.restart).toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(u.cancel).toHaveBeenCalled()
  })

  // A restart another copy refused: still ready, with the reason
  it('tells why a restart did not go on', () => {
    render(
      <UpdateProgressBar
        variant="full"
        update={update({
          state: 'ready',
          to: '2.46.0',
          message: 'Not restarted: another copy of the app is running.',
        })}
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Not restarted: another copy of the app is running.',
    )
    expect(screen.getByRole('button', { name: 'Restart' })).toBeInTheDocument()
  })

  it('offers nothing to stop while cancelling or restarting', () => {
    for (const [state, text] of [
      ['cancelling', 'Cancelling…'],
      ['restarting', 'Restarting…'],
    ] as const) {
      const { unmount } = render(
        <UpdateProgressBar variant="full" update={update({ state })} />,
      )
      expect(screen.getByText(text)).toBeInTheDocument()
      expect(screen.queryByRole('button')).toBeNull()
      unmount()
    }
  })

  it('tells a failure with its details, and an end, both dismissed', () => {
    const u = update({ state: 'failed', message: 'not signed', details: true })
    const { unmount } = render(<UpdateProgressBar variant="full" update={u} />)
    expect(screen.getByText('not signed')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Details' })).toHaveAttribute(
      'href',
      '/desktop/update',
    )
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(u.cancel).toHaveBeenCalled()
    unmount()
    render(
      <UpdateProgressBar
        variant="full"
        update={update({ state: 'done', message: 'Termote now runs v2.46.0' })}
      />,
    )
    expect(screen.getByText('Termote now runs v2.46.0')).toBeInTheDocument()
    expect(screen.queryByRole('link')).toBeNull()
  })

  // rail and header: an icon button opening the row in a popover
  it.each(['rail', 'header'] as const)('opens the row from the %s', (v) => {
    const u = update({ state: 'app', to: '2.46.0', done: 30, total: 100 })
    render(<UpdateProgressBar variant={v} update={u} />)
    const chip = screen.getByTestId('update-progress-chip')
    expect(chip).toHaveAttribute('aria-expanded', 'false')
    expect(chip).toHaveAccessibleName('Update: Downloading v2.46.0 30%')
    fireEvent.click(chip)
    expect(chip).toHaveAttribute('aria-expanded', 'true')
    const pop = screen.getByTestId('update-progress-popover')
    fireEvent.click(
      within(pop).getByRole('button', { name: 'Cancel the download' }),
    )
    expect(u.cancel).toHaveBeenCalled()
  })

  // The icon's dot and name follow the state; no percentage outside the
  // download
  it.each([
    ['server', '', 'Update: Updating the server'],
    ['ready', 'bg-accent', 'Update: v2.46.0 is ready'],
    ['failed', 'bg-danger', 'Update: The update did not complete'],
    ['done', 'bg-fg-muted', 'Update:'],
  ] as const)('marks the %s state on the icon', (state, dot, name) => {
    render(
      <UpdateProgressBar
        variant="rail"
        update={update({ state, to: '2.46.0' })}
      />,
    )
    const chip = screen.getByTestId('update-progress-chip')
    expect(chip).toHaveAccessibleName(name)
    const mark = chip.querySelector('.rounded-full')
    if (dot) expect(mark).toHaveClass(dot)
    else expect(mark).toBeNull()
  })

  it('closes the popover with Escape, focus back on the icon', () => {
    render(
      <UpdateProgressBar
        variant="header"
        update={update({ state: 'server' })}
      />,
    )
    const chip = screen.getByTestId('update-progress-chip')
    fireEvent.click(chip)
    fireEvent.keyDown(screen.getByTestId('update-progress-popover'), {
      key: 'Escape',
    })
    expect(screen.queryByTestId('update-progress-popover')).toBeNull()
    expect(chip).toHaveFocus()
    // A second tap on the icon closes it too, its pointerdown closing nothing
    fireEvent.click(chip)
    fireEvent.pointerDown(chip)
    fireEvent.click(chip)
    expect(screen.queryByTestId('update-progress-popover')).toBeNull()
  })
})
