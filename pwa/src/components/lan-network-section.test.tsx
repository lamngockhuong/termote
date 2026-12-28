import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { formatDate } from '../i18n/format'
import { renderWithLocale } from '../i18n/test-utils'
import type { LanNetworkView } from '../utils/lan-network'

const mock = vi.hoisted(() => ({ cuts: false }))
vi.mock('../utils/lan-network', async (orig) => ({
  ...(await orig<typeof import('../utils/lan-network')>()),
  opensOverLan: () => mock.cuts,
}))

import { LAN_READ_MS, LanNetworkSection } from './lan-network-section'

const HOME = {
  id: 'a',
  subnet: '192.0.2.0/24',
  addedAt: '2026-12-01T09:00:00Z',
  inUse: true,
}
const OFFICE = { ...HOME, id: 'b', subnet: '198.51.100.0/24', inUse: false }
const view = (o: Partial<LanNetworkView> = {}): LanNetworkView => ({
  state: 'trusted',
  block: false,
  fileUnusable: false,
  networks: [HOME, OFFICE],
  unidentified: [],
  served: [],
  ...o,
})
const state = { setBlock: vi.fn(), forget: vi.fn(), refresh: vi.fn() }
const show = (v = view()) =>
  render(<LanNetworkSection view={v} state={state} />)
const toggle = () =>
  screen.getByRole('switch', {
    name: 'Block other devices on unknown networks',
  })
const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
const flip = () =>
  act(async () => {
    fireEvent.click(toggle())
  })

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  })
  mock.cuts = false
  state.setBlock.mockReset().mockResolvedValue('done')
  state.forget.mockReset().mockResolvedValue('done')
  state.refresh.mockReset()
})

describe('LanNetworkSection', () => {
  it('lists the trusted networks, the one in use marked', () => {
    show()
    expect(screen.getByText('192.0.2.0/24')).toBeInTheDocument()
    expect(screen.getByText('198.51.100.0/24')).toBeInTheDocument()
    expect(screen.getAllByText('In use')).toHaveLength(1)
    // The day in the time zone of the machine the test runs on
    const day = formatDate(Date.parse(HOME.addedAt), 'en')
    expect(screen.getAllByText(`Added ${day}`)).toHaveLength(2)
    expect(screen.queryByText('Not identified')).toBeNull()
  })

  it('leaves out a date it cannot read', () => {
    show(view({ networks: [{ ...HOME, addedAt: '' }] }))
    expect(screen.queryByText(/^Added/)).toBeNull()
  })

  it('says there is none, and lists the cards not identified', () => {
    show(
      view({
        networks: [],
        unidentified: [{ card: 'tun\u202e0', subnet: '203.0.113.0/24' }],
      }),
    )
    expect(screen.getByText('No trusted network yet.')).toBeInTheDocument()
    expect(screen.getByText('203.0.113.0/24')).toBeInTheDocument()
    // An invisible character of a card's name is shown as one
    expect(screen.queryByText('tun\u202e0')).toBeNull()
  })

  it('turns blocking on and off', async () => {
    const { rerender } = show()
    await flip()
    expect(state.setBlock).toHaveBeenLastCalledWith(true)
    mock.cuts = true
    rerender(<LanNetworkSection view={view({ block: true })} state={state} />)
    // Off never cuts anyone: not asked
    await flip()
    expect(state.setBlock).toHaveBeenLastCalledWith(false)
  })

  it('names every subnet that can connect while blocking is on', () => {
    const served = ['192.0.2.0/24', '198.51.100.0/24']
    const { unmount } = show(view({ block: true, served }))
    expect(screen.getByRole('note')).toHaveTextContent(
      'Only devices in 192.0.2.0/24, 198.51.100.0/24 can connect over the LAN now.',
    )
    unmount()
    renderWithLocale(
      <LanNetworkSection view={view({ block: true, served })} state={state} />,
      'vi',
    )
    expect(screen.getByRole('note')).toHaveTextContent(
      'Hiện chỉ thiết bị trong dải mạng 192.0.2.0/24, 198.51.100.0/24 vào được',
    )
  })

  it('reads the networks again while it is on screen, slowly', () => {
    vi.useFakeTimers()
    const visibility = vi.spyOn(document, 'visibilityState', 'get')
    try {
      const { unmount } = show()
      // Settings read them as it opened
      expect(state.refresh).not.toHaveBeenCalled()
      vi.advanceTimersByTime(LAN_READ_MS)
      expect(state.refresh).toHaveBeenCalledTimes(1)
      visibility.mockReturnValue('hidden')
      fireEvent(document, new Event('visibilitychange'))
      vi.advanceTimersByTime(4 * LAN_READ_MS)
      expect(state.refresh).toHaveBeenCalledTimes(1)
      visibility.mockReturnValue('visible')
      fireEvent(document, new Event('visibilitychange'))
      expect(state.refresh).toHaveBeenCalledTimes(2)
      unmount()
      fireEvent(document, new Event('visibilitychange'))
      vi.advanceTimersByTime(4 * LAN_READ_MS)
      expect(state.refresh).toHaveBeenCalledTimes(2)
    } finally {
      visibility.mockRestore()
      vi.useRealTimers()
    }
  })

  it('names none with blocking off', () => {
    show()
    expect(screen.queryByText(/can connect/)).toBeNull()
  })

  it('stops trusting a network', async () => {
    show()
    await press('Stop trusting 198.51.100.0/24')
    expect(state.forget).toHaveBeenCalledWith('b')
  })

  it('asks before a change that may cut this page off', async () => {
    mock.cuts = true
    show()
    await flip()
    expect(state.setBlock).not.toHaveBeenCalled()
    expect(screen.getByText(/termote network block off/)).toBeInTheDocument()
    await press('Cancel')
    expect(state.setBlock).not.toHaveBeenCalled()
    await flip()
    await press('Block')
    expect(state.setBlock).toHaveBeenCalledWith(true)
    await press('Stop trusting 192.0.2.0/24')
    expect(state.forget).not.toHaveBeenCalled()
    expect(screen.getByText(/termote network trust/)).toBeInTheDocument()
    // Blocking is off in this view: it may have been turned on elsewhere
    expect(screen.getByText(/^You opened .* If blocking is on/)).toBeVisible()
    await press('Stop trusting')
    expect(state.forget).toHaveBeenCalledWith('a')
  })

  it('tells a cut connection as that, not as an error', async () => {
    mock.cuts = true
    state.setBlock.mockResolvedValue('lost')
    show()
    await flip()
    await press('Block')
    expect(screen.getByRole('status')).toHaveTextContent(
      'closed before Termote answered',
    )
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('says only that there was no answer when the change cuts nobody here', async () => {
    state.setBlock.mockResolvedValue('lost')
    show()
    await flip()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'may not have been made',
    )
    expect(screen.queryByText(/now be blocked/)).toBeNull()
  })

  it('says what went wrong', async () => {
    show()
    state.setBlock.mockResolvedValue('undone')
    await flip()
    expect(screen.getByRole('alert')).toHaveTextContent('nothing changed')
    state.setBlock.mockRejectedValue(
      new RequestError(500, 'network_save_failed', 'x'),
    )
    await flip()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'could not save the trusted networks',
    )
    state.setBlock.mockRejectedValue(new Error('x'))
    await flip()
    expect(screen.getByRole('alert')).toBeInTheDocument()
    expect(toggle()).toBeEnabled()
  })

  it('says when blocking has no effect, and offers only to turn it off', () => {
    show(view({ state: 'unsupported', block: true, networks: [] }))
    expect(screen.getByText(/^Not in effect/)).toBeInTheDocument()
    expect(toggle()).toBeChecked()
    expect(screen.queryByText('Trusted networks')).toBeNull()
  })

  it('says when the saved networks cannot be read', () => {
    show(view({ block: true, fileUnusable: true, networks: [] }))
    expect(screen.getByText(/cannot be read/)).toBeInTheDocument()
  })
})
