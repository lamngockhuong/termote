import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  DesktopAppSettings,
  DesktopAppSettingsChange,
  DesktopAwakeState,
} from '../utils/desktop-app-settings'
import { DESKTOP_APP_POLL_MS, DesktopAppSection } from './desktop-app-section'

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

const awakeState = (o: Partial<DesktopAwakeState> = {}): DesktopAwakeState => ({
  supported: true,
  holding: false,
  working: 0,
  onBattery: false,
  reason: 'noAgents',
  ...o,
})

const settings = (o: Partial<DesktopAppSettings> = {}): DesktopAppSettings => ({
  closeToBackground: true,
  closeAvailable: true,
  platform: 'windows',
  awake: { whileWorking: true, onBattery: false },
  awakeState: awakeState(),
  ...o,
})

const WHILE_WORKING = 'Keep the computer awake while agents work'
const ON_BATTERY = 'Also on battery'
const awakeSwitch = (name: string) =>
  screen.getByRole('switch', { name }) as HTMLButtonElement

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
afterEach(() => {
  vi.useRealTimers()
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
    const sw = await show()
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
    expect(awakeSwitch(WHILE_WORKING).disabled).toBe(true)
    expect(awakeSwitch(ON_BATTERY).disabled).toBe(true)
    expect(screen.getByRole('alert')).toBeTruthy()
    expect(screen.queryByRole('status')).toBeNull()
  })
})

describe('DesktopAppSection: keeping the computer awake', () => {
  it('shows the defaults: on while working, off on battery', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    expect(
      screen.getByRole('region', { name: 'Keep this computer awake' }),
    ).toBeTruthy()
    expect(awakeSwitch(WHILE_WORKING).getAttribute('aria-checked')).toBe('true')
    expect(awakeSwitch(ON_BATTERY).getAttribute('aria-checked')).toBe('false')
    expect(awakeSwitch(ON_BATTERY).disabled).toBe(false)
    expect(screen.getByRole('status').textContent).toBe(
      'No agent is working now',
    )
  })

  it.each([
    [
      awakeState({ holding: true, working: 1, reason: 'holding' }),
      'Keeping this computer awake: 1 agent working',
    ],
    [
      awakeState({ holding: true, working: 3, reason: 'holding' }),
      'Keeping this computer awake: 3 agents working',
    ],
    [awakeState({ onBattery: true, reason: 'battery' }), 'Paused: on battery'],
    [
      awakeState({ reason: 'unreachable' }),
      'Waiting: the Termote server cannot be reached',
    ],
    [
      awakeState({ supported: false, reason: 'unsupported' }),
      'Not available on this desktop',
    ],
    [awakeState({ reason: 'failed' }), "The system refused; see the app's log"],
  ])('tells what the app does: %o', async (state, text) => {
    mock.read.mockResolvedValue(settings({ awakeState: state }))
    await show()
    expect(screen.getByRole('status').textContent).toBe(text)
  })

  it('says nothing while turned off, and locks the battery switch', async () => {
    mock.read.mockResolvedValue(
      settings({
        awake: { whileWorking: false, onBattery: true },
        awakeState: awakeState({ reason: 'off' }),
      }),
    )
    await show()
    expect(screen.queryByRole('status')).toBeNull()
    expect(awakeSwitch(WHILE_WORKING).getAttribute('aria-checked')).toBe(
      'false',
    )
    expect(awakeSwitch(ON_BATTERY).disabled).toBe(true)
  })

  it('changes each choice and shows what the app kept', async () => {
    mock.read.mockResolvedValue(settings())
    mock.change.mockResolvedValueOnce(
      settings({
        awake: { whileWorking: false, onBattery: false },
        awakeState: awakeState({ reason: 'off' }),
      }),
    )
    await show()
    await act(async () => {
      fireEvent.click(awakeSwitch(WHILE_WORKING))
    })
    expect(mock.change).toHaveBeenLastCalledWith({
      awake: { whileWorking: false },
    })
    expect(awakeSwitch(ON_BATTERY).disabled).toBe(true)
    mock.change.mockResolvedValueOnce(
      settings({ awake: { whileWorking: true, onBattery: false } }),
    )
    await act(async () => {
      fireEvent.click(awakeSwitch(WHILE_WORKING))
    })
    mock.change.mockResolvedValueOnce(
      settings({ awake: { whileWorking: true, onBattery: true } }),
    )
    await act(async () => {
      fireEvent.click(awakeSwitch(ON_BATTERY))
    })
    expect(mock.change).toHaveBeenLastCalledWith({ awake: { onBattery: true } })
    expect(awakeSwitch(ON_BATTERY).getAttribute('aria-checked')).toBe('true')
  })

  it('reads again while open, so the line follows the agents', async () => {
    vi.useFakeTimers()
    mock.read.mockResolvedValue(settings())
    await show()
    expect(screen.getByRole('status').textContent).toBe(
      'No agent is working now',
    )
    mock.read.mockResolvedValue(
      settings({
        awakeState: awakeState({
          holding: true,
          working: 2,
          reason: 'holding',
        }),
      }),
    )
    await act(async () => {
      vi.advanceTimersByTime(DESKTOP_APP_POLL_MS)
    })
    expect(screen.getByRole('status').textContent).toBe(
      'Keeping this computer awake: 2 agents working',
    )
    // A read that fails keeps what is shown, without an alert.
    mock.read.mockResolvedValue(null)
    await act(async () => {
      vi.advanceTimersByTime(DESKTOP_APP_POLL_MS)
    })
    expect(screen.getByRole('status').textContent).toBe(
      'Keeping this computer awake: 2 agents working',
    )
    expect(screen.queryByRole('alert')).toBeNull()
    expect(mock.read).toHaveBeenCalledTimes(3)
  })

  it('drops a read again that lands while a change is on its way', async () => {
    vi.useFakeTimers()
    mock.read.mockResolvedValue(settings())
    let answer: (s: DesktopAppSettings | null) => void = () => {}
    mock.change.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    await show()
    await act(async () => {
      fireEvent.click(awakeSwitch(WHILE_WORKING))
    })
    mock.read.mockResolvedValue(
      settings({ awakeState: awakeState({ reason: 'failed' }) }),
    )
    await act(async () => {
      vi.advanceTimersByTime(DESKTOP_APP_POLL_MS)
    })
    expect(screen.getByRole('status').textContent).toBe(
      'No agent is working now',
    )
    await act(async () => {
      answer(
        settings({
          awake: { whileWorking: false, onBattery: false },
          awakeState: awakeState({ reason: 'off' }),
        }),
      )
    })
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('stops reading when closed, and ignores a read in flight', async () => {
    vi.useFakeTimers()
    mock.read.mockResolvedValue(settings())
    const { unmount } = render(<DesktopAppSection />)
    await act(async () => {})
    let answer: (s: DesktopAppSettings | null) => void = () => {}
    mock.read.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    await act(async () => {
      vi.advanceTimersByTime(DESKTOP_APP_POLL_MS)
    })
    unmount()
    await act(async () => {
      answer(settings())
      vi.advanceTimersByTime(DESKTOP_APP_POLL_MS * 3)
    })
    expect(mock.read).toHaveBeenCalledTimes(2)
  })
})
