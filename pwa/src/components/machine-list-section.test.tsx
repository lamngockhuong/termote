import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { MachineInfo, MachineStatus } from '../hooks/use-mux-api'
import { RequestError } from '../hooks/use-mux-api'
import { MACHINES_CHANGED } from '../utils/desktop-tools'
import { MachineListSection } from './machine-list-section'

const retryMachine = vi.hoisted(() => vi.fn())
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  retryMachine,
}))

const box = (status: string, id = 'a', label = 'Box'): MachineInfo => ({
  id,
  label,
  status: status as MachineStatus,
})

const retryButton = () =>
  screen.queryByRole('button', { name: 'Try connecting to Box again now' })

describe('MachineListSection', () => {
  beforeEach(() => {
    retryMachine.mockReset()
  })

  it('says how to add one, with or without a machine', () => {
    const { rerender } = render(
      <MachineListSection machines={[]} readOnly={false} />,
    )
    expect(screen.getByText('No machine yet.')).toBeInTheDocument()
    expect(screen.getByText('termote machine add <alias>')).toBeInTheDocument()
    rerender(<MachineListSection machines={[box('online')]} readOnly={false} />)
    expect(screen.queryByText('No machine yet.')).toBeNull()
    expect(screen.getByText('termote machine add <alias>')).toBeInTheDocument()
  })

  it('lists each machine with its status, and changes none', () => {
    render(
      <MachineListSection
        machines={[
          box('online'),
          box('disabled', 'b', 'Pi'),
          box('connecting', 'c', 'Lab'),
        ]}
        readOnly={false}
      />,
    )
    expect(screen.getByText('Box')).toBeInTheDocument()
    expect(screen.getByText('Online')).toBeInTheDocument()
    expect(screen.getByText('Disabled')).toBeInTheDocument()
    expect(screen.getByText('Connecting')).toBeInTheDocument()
    expect(screen.getByText(/termote machine enable/)).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('offers Retry for a failed machine, not to a view-only device', () => {
    const { rerender } = render(
      <MachineListSection machines={[box('hostkey')]} readOnly={false} />,
    )
    expect(retryButton()).toBeInTheDocument()
    expect(screen.getByText(/termote machine status/)).toBeInTheDocument()
    // A status only a newer server knows reads as offline
    rerender(<MachineListSection machines={[box('new')]} readOnly={false} />)
    expect(screen.getByText('Offline')).toBeInTheDocument()
    expect(retryButton()).toBeInTheDocument()
    rerender(<MachineListSection machines={[box('hostkey')]} readOnly />)
    expect(retryButton()).toBeNull()
  })

  it.each([
    ['online', 'status', 'Box is online again.'],
    ['unauthorized', 'alert', 'Box is still not reachable: Key refused.'],
  ])('says what a retry reached: %s', async (reached, role, text) => {
    const changed = vi.fn()
    window.addEventListener(MACHINES_CHANGED, changed)
    let done: (s: string) => void = () => {}
    retryMachine.mockReturnValue(new Promise((r) => (done = r)))
    render(<MachineListSection machines={[box('offline')]} readOnly={false} />)
    fireEvent.click(retryButton()!)
    expect(retryMachine).toHaveBeenCalledWith('a')
    expect(retryButton()).toBeDisabled()
    expect(retryButton()).toHaveTextContent('Retrying…')
    await act(async () => done(reached))
    expect(screen.getByRole(role)).toHaveTextContent(text)
    expect(retryButton()).toBeEnabled()
    expect(changed).toHaveBeenCalledTimes(1)
    window.removeEventListener(MACHINES_CHANGED, changed)
  })

  it('says when a retry could not be sent, but not a view-only refusal', async () => {
    render(<MachineListSection machines={[box('offline')]} readOnly={false} />)
    retryMachine.mockRejectedValueOnce(new Error('down'))
    await act(async () => fireEvent.click(retryButton()!))
    expect(screen.getByRole('alert')).toHaveTextContent('Could not retry Box.')
    retryMachine.mockRejectedValueOnce(new RequestError(403, 'view_only', 'no'))
    await act(async () => fireEvent.click(retryButton()!))
    expect(screen.queryByRole('alert')).toBeNull()
    expect(retryButton()).toBeEnabled()
  })

  it('still has the list read again when it closed during a retry', async () => {
    const changed = vi.fn()
    window.addEventListener(MACHINES_CHANGED, changed)
    let done: (s: string) => void = () => {}
    retryMachine.mockReturnValue(new Promise((r) => (done = r)))
    const { unmount } = render(
      <MachineListSection machines={[box('offline')]} readOnly={false} />,
    )
    fireEvent.click(retryButton()!)
    unmount()
    await act(async () => done('online'))
    expect(changed).toHaveBeenCalledTimes(1)
    window.removeEventListener(MACHINES_CHANGED, changed)
  })
})
