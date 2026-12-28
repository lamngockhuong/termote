import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import type { LanNetworkRef } from '../utils/lan-network'

const mock = vi.hoisted(() => ({
  desktop: false,
  overLan: false,
  trust: vi.fn(),
  preview: vi.fn(),
  apply: vi.fn(),
  copy: vi.fn(async () => 'ok'),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  trustLanNetwork: (id: string) => mock.trust(id),
}))
vi.mock('../utils/desktop', async (orig) => ({
  ...(await orig<typeof import('../utils/desktop')>()),
  isDesktop: () => mock.desktop,
}))
vi.mock('../utils/lan-network', async (orig) => ({
  ...(await orig<typeof import('../utils/lan-network')>()),
  opensOverLan: () => mock.overLan,
}))
vi.mock('../utils/desktop-start-options', () => ({
  previewStartOptions: (c: unknown) => mock.preview(c),
  applyStartOptions: (c: unknown) => mock.apply(c),
}))
vi.mock('../utils/copy-text', () => ({ copyText: mock.copy }))

import { LanNetworkBanner } from './lan-network-banner'

const ref = (o: Partial<LanNetworkRef> = {}): LanNetworkRef => ({
  id: 'n1',
  trust: 'ok',
  noAuth: false,
  blocking: false,
  ...o,
})
const onRefresh = vi.fn(async () => {})
const onNotice = vi.fn()
const element = (lan?: LanNetworkRef, machine?: string) => (
  <LanNetworkBanner
    lan={lan}
    machine={machine}
    onRefresh={onRefresh}
    onNotice={onNotice}
  />
)
const button = (name: string) => screen.queryByRole('button', { name })
const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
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
  sessionStorage.clear()
  vi.clearAllMocks()
  mock.desktop = false
  mock.overLan = false
  mock.trust.mockResolvedValue({ served: [] })
})

describe('LanNetworkBanner', () => {
  it('shows nothing without an untrusted network', () => {
    render(element())
    expect(screen.queryByRole('status')).toBeNull()
  })

  it.each([
    [{}, 'warning', 'open the Termote sign-in page', true, true, true],
    [{ noAuth: true }, 'danger', 'asks for no sign-in', false, true, true],
    [
      { noAuth: true, trust: 'local_only' },
      'danger',
      'open Termote on the computer it runs on',
      false,
      true,
      false,
    ],
    [
      { trust: 'unidentified' },
      'warning',
      'cannot identify this network',
      true,
      true,
      false,
    ],
    [
      { trust: 'unidentified', noAuth: true },
      'danger',
      'cannot identify this network and asks for no sign-in',
      false,
      true,
      false,
    ],
    [{ blocking: true }, 'info', 'refuses other devices', true, false, true],
    [
      { blocking: true, trust: 'unidentified' },
      'info',
      'refuses other devices',
      true,
      false,
      false,
    ],
  ] as [Partial<LanNetworkRef>, string, string, boolean, boolean, boolean][])(
    '%j: %s',
    (o, variant, text, later, off, trust) => {
      render(element(ref(o)))
      const banner = screen.getByRole('status')
      expect(banner).toHaveAttribute('data-variant', variant)
      expect(banner).toHaveTextContent(text)
      expect(!!button('Later')).toBe(later)
      expect(!!button('Turn LAN off')).toBe(off)
      expect(!!button('Trust this network')).toBe(trust)
    },
  )

  it('speaks Vietnamese, and names the machine it is not about', () => {
    renderWithLocale(element(ref(), 'Box'), 'vi')
    expect(screen.getByRole('status')).toHaveTextContent(
      'LAN đang bật ở một mạng lạ.',
    )
    expect(screen.getByRole('status')).toHaveTextContent('không phải Box')
    expect(button('Tin cậy mạng này')).toBeInTheDocument()
  })

  it('trusts the network shown, then reads again', async () => {
    render(element(ref()))
    await press('Trust this network')
    expect(mock.trust).toHaveBeenCalledExactlyOnceWith('n1')
    expect(onRefresh).toHaveBeenCalledOnce()
    expect(onNotice).not.toHaveBeenCalled()
  })

  it('says which subnets can connect once trusted with blocking on', async () => {
    mock.trust.mockResolvedValue({
      served: ['192.0.2.0/24', '198.51.100.0/24'],
    })
    const { unmount } = render(element(ref({ blocking: true })))
    await press('Trust this network')
    expect(onNotice).toHaveBeenCalledExactlyOnceWith(
      'Network trusted. Only devices in 192.0.2.0/24, 198.51.100.0/24 can connect over the LAN.',
      'success',
    )
    expect(onRefresh).toHaveBeenCalledOnce()
    unmount()
    renderWithLocale(element(ref({ blocking: true })), 'vi')
    await press('Tin cậy mạng này')
    expect(onNotice).toHaveBeenLastCalledWith(
      expect.stringContaining('Chỉ thiết bị trong dải mạng 192.0.2.0/24'),
      'success',
    )
  })

  it('shows the network the machine moved to, and does not trust it by itself', async () => {
    mock.trust.mockRejectedValue(new RequestError(409, 'network_changed', 'x'))
    const { rerender } = render(element(ref()))
    await press('Trust this network')
    expect(onNotice).toHaveBeenCalledWith(
      expect.stringContaining('on another network now'),
      'danger',
    )
    expect(onRefresh).toHaveBeenCalledOnce()
    rerender(element(ref({ id: 'n2' })))
    expect(button('Trust this network')).toBeEnabled()
    expect(mock.trust).toHaveBeenCalledOnce()
  })

  it('says so when the server does not answer', async () => {
    mock.trust.mockRejectedValue(new TypeError('Failed to fetch'))
    render(element(ref()))
    await press('Trust this network')
    expect(onNotice).toHaveBeenCalledWith(
      expect.stringContaining('did not answer'),
      'danger',
    )
  })

  it('is put off for this network, in this tab', async () => {
    const { unmount } = render(element(ref()))
    await press('Later')
    expect(screen.queryByRole('status')).toBeNull()
    unmount()
    // The page loaded again
    const { rerender } = render(element(ref()))
    expect(screen.queryByRole('status')).toBeNull()
    rerender(element(ref({ id: 'n2' })))
    expect(screen.getByRole('status')).toBeInTheDocument()
    // Both put off: back on the first, still none
    await press('Later')
    rerender(element(ref()))
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('shows the command to run in a browser', async () => {
    render(element(ref()))
    await press('Turn LAN off')
    expect(screen.getByText('termote restart --lan=false')).toBeInTheDocument()
    expect(screen.queryByRole('note')).toBeNull()
    await press('Copy the command')
    expect(mock.copy).toHaveBeenCalledWith('termote restart --lan=false')
    await press('Close')
    expect(screen.queryByText('termote restart --lan=false')).toBeNull()
    expect(mock.preview).not.toHaveBeenCalled()
  })

  it('warns a page opened over the network that it loses its connection', async () => {
    mock.overLan = true
    render(element(ref()))
    await press('Turn LAN off')
    expect(screen.getByRole('note')).toHaveTextContent('loses its connection')
  })

  describe('in the desktop app', () => {
    beforeEach(() => {
      mock.desktop = true
      mock.preview.mockResolvedValue({ kind: 'ok' })
    })

    it('turns LAN access off', async () => {
      mock.apply.mockResolvedValue({ kind: 'done' })
      render(element(ref()))
      await press('Turn LAN off')
      expect(mock.preview).toHaveBeenCalledWith({ lan: false })
      expect(mock.apply).toHaveBeenCalledWith({ lan: false })
      expect(onRefresh).toHaveBeenCalledOnce()
      expect(onNotice).toHaveBeenCalledWith(
        'Termote runs with the new options.',
        'success',
      )
    })

    it('does nothing more when the user says no', async () => {
      mock.apply.mockResolvedValue({ kind: 'cancelled' })
      render(element(ref()))
      await press('Turn LAN off')
      expect(onNotice).not.toHaveBeenCalled()
      expect(onRefresh).not.toHaveBeenCalled()
      expect(button('Turn LAN off')).toBeEnabled()
    })

    it('says why it was refused', async () => {
      mock.preview.mockResolvedValue({ kind: 'busy' })
      render(element(ref()))
      await press('Turn LAN off')
      expect(mock.apply).not.toHaveBeenCalled()
      expect(onNotice).toHaveBeenCalledWith(
        expect.stringContaining('in progress'),
        'danger',
      )
    })
  })
})
