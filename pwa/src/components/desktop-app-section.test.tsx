import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  DesktopAppSettings,
  DesktopAppSettingsChange,
} from '../utils/desktop-app-settings'
import { DesktopAppSection } from './desktop-app-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<DesktopAppSettings | null>>(),
  change:
    vi.fn<
      (c: DesktopAppSettingsChange) => Promise<DesktopAppSettings | null>
    >(),
}))
vi.mock('../utils/desktop-app-settings', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-app-settings')>()),
  fetchDesktopAppSettings: () => mock.read(),
  changeDesktopAppSettings: (c: DesktopAppSettingsChange) => mock.change(c),
}))

const settings = (o: Partial<DesktopAppSettings> = {}): DesktopAppSettings => ({
  closeToBackground: true,
  closeAvailable: true,
  platform: 'windows',
  ...o,
})

async function show() {
  render(<DesktopAppSection />)
  await act(async () => {})
  return screen.getByRole('switch', {
    name: 'Keep running in the background when the window closes',
  })
}

beforeEach(() => {
  mock.read.mockReset()
  mock.change.mockReset()
})

describe('DesktopAppSection', () => {
  it('shows the setting on, with how to quit from the tray', async () => {
    mock.read.mockResolvedValue(settings())
    const sw = await show()
    expect(sw.getAttribute('aria-checked')).toBe('true')
    expect((sw as HTMLButtonElement).disabled).toBe(false)
    expect(
      screen.getByText(/Quit Termote in the tray icon's menu/),
    ).toBeTruthy()
  })

  it('names the Dock on macOS', async () => {
    mock.read.mockResolvedValue(settings({ platform: 'darwin' }))
    await show()
    expect(screen.getByText(/press Cmd\+Q/)).toBeTruthy()
  })

  it('locks the switch off on Linux without a tray icon', async () => {
    mock.read.mockResolvedValue(
      settings({ closeAvailable: false, platform: 'linux' }),
    )
    const sw = await show()
    expect(sw.getAttribute('aria-checked')).toBe('false')
    expect((sw as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByText(/closing the window quits Termote/)).toBeTruthy()
  })

  it('turns the setting off and shows what the app kept', async () => {
    mock.read.mockResolvedValue(settings())
    mock.change.mockResolvedValue(settings({ closeToBackground: false }))
    const sw = await show()
    await act(async () => {
      fireEvent.click(sw)
    })
    expect(mock.change).toHaveBeenCalledWith({ closeToBackground: false })
    expect(sw.getAttribute('aria-checked')).toBe('false')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('tells when the app does not keep the change, keeping the old state', async () => {
    mock.read.mockResolvedValue(settings())
    mock.change.mockResolvedValue(null)
    const sw = await show()
    await act(async () => {
      fireEvent.click(sw)
    })
    expect(sw.getAttribute('aria-checked')).toBe('true')
    expect(screen.getByRole('alert').textContent).toBe(
      'The desktop app did not answer. Try again.',
    )
  })

  it('shows nothing for a reply that comes after the section closed', async () => {
    let answer: (s: DesktopAppSettings | null) => void = () => {}
    mock.read.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    const { unmount } = render(<DesktopAppSection />)
    unmount()
    await act(async () => {
      answer(settings())
    })
    expect(mock.read).toHaveBeenCalledTimes(1)
  })

  it('leaves a change answered after the section closed alone', async () => {
    mock.read.mockResolvedValue(settings())
    let answer: (s: DesktopAppSettings | null) => void = () => {}
    mock.change.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    render(<DesktopAppSection />)
    await act(async () => {})
    const sw = screen.getByRole('switch')
    await act(async () => {
      fireEvent.click(sw)
    })
    expect((sw as HTMLButtonElement).disabled).toBe(true)
    cleanup()
    await act(async () => {
      answer(null)
    })
    expect(mock.change).toHaveBeenCalledWith({ closeToBackground: false })
  })

  it('tells when the app does not answer at all', async () => {
    mock.read.mockResolvedValue(null)
    const sw = await show()
    expect((sw as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByRole('alert')).toBeTruthy()
  })
})
