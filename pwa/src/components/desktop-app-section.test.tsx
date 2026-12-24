import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  DesktopAppSettings,
  DesktopAppSettingsChange,
  DesktopAppSettingsError,
  DesktopAwakeState,
  DesktopShortcutAction,
} from '../utils/desktop-app-settings'
import { DESKTOP_APP_POLL_MS, DesktopAppSection } from './desktop-app-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<DesktopAppSettings | null>>(),
  change:
    vi.fn<
      (c: DesktopAppSettingsChange) => Promise<DesktopAppSettings | null>
    >(),
  shortcut:
    vi.fn<
      (
        a: DesktopShortcutAction,
        chord: string,
      ) => Promise<DesktopAppSettings | DesktopAppSettingsError>
    >(),
}))
const updateCheck = vi.hoisted(() => ({
  app: null as null | { version: string; canUpdate: boolean; store?: boolean },
}))
vi.mock('../hooks/use-update-check', () => ({
  useUpdateCheck: () => ({ app: updateCheck.app }),
}))
// The log block has its own tests (desktop-app-log.test.tsx)
vi.mock('./desktop-app-log', () => ({
  DesktopAppLog: () => <div data-testid="app-log" />,
}))
vi.mock('../utils/desktop-app-settings', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-app-settings')>()),
  fetchDesktopAppSettings: () => mock.read(),
  changeDesktopAppSettings: (c: DesktopAppSettingsChange) => mock.change(c),
  setDesktopShortcut: (a: DesktopShortcutAction, chord: string) =>
    mock.shortcut(a, chord),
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
  shortcuts: { toggle: '', nextWaiting: '' },
  shortcutState: { toggle: 'none', nextWaiting: 'none' },
  shortcutMode: 'direct',
  zoom: 1,
  launchAtLogin: false,
  launchAtLoginState: 'off',
  launchAtLoginReason: '',
  startupSettings: false,
  linkHandler: 'unavailable',
  autoDownloadUpdates: true,
  debug: false,
  debugRun: '',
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
  updateCheck.app = null
  mock.read.mockReset()
  mock.change.mockReset()
  mock.shortcut.mockReset()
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
    // What it does is the switch's hint, out of sight
    const hint = screen.getByText(/Quit Termote in the tray icon's menu/)
    expect(hint).toHaveClass('sr-only')
    expect(sw).toHaveAttribute('aria-describedby', hint.id)
    // The app's own log, under the settings
    expect(screen.getByTestId('app-log')).toBeTruthy()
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
    // Why it is held shows always
    expect(
      screen.getByText(/closing the window quits Termote/),
    ).not.toHaveClass('sr-only')
    expect(sw).not.toHaveAttribute('aria-describedby')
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

describe('DesktopAppSection: interface size', () => {
  const button = (name: string) =>
    screen.getByRole('button', { name }) as HTMLButtonElement

  it('shows the size, with the keys that change it', async () => {
    mock.read.mockResolvedValue(settings({ zoom: 1.25 }))
    await show()
    expect(screen.getByRole('region', { name: 'Interface size' })).toBeTruthy()
    expect(screen.getByText('125%')).toBeTruthy()
    const hint = screen.getByText(
      'Ctrl + and Ctrl − change it in every window, Ctrl 0 sets it back.',
    )
    expect(hint).toHaveClass('sr-only')
    expect(button('Smaller interface')).toHaveAttribute(
      'aria-describedby',
      hint.id,
    )
    expect(button('Larger interface')).toHaveAttribute(
      'aria-describedby',
      hint.id,
    )
    expect(button('Reset').disabled).toBe(false)
  })

  it('names Cmd on macOS', async () => {
    mock.read.mockResolvedValue(settings({ platform: 'darwin' }))
    await show()
    expect(screen.getByText(/^Cmd \+ and Cmd −/)).toBeTruthy()
  })

  it('steps the size up, down and back, showing what the app kept', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    expect(button('Reset').disabled).toBe(true)
    mock.change.mockResolvedValue(settings({ zoom: 1.1 }))
    await act(async () => {
      fireEvent.click(button('Larger interface'))
    })
    expect(mock.change).toHaveBeenLastCalledWith({ zoom: 1.1 })
    expect(screen.getByText('110%')).toBeTruthy()
    mock.change.mockResolvedValue(settings({ zoom: 1 }))
    await act(async () => {
      fireEvent.click(button('Smaller interface'))
    })
    expect(mock.change).toHaveBeenLastCalledWith({ zoom: 1 })
    mock.change.mockResolvedValue(settings({ zoom: 1.5 }))
    await act(async () => {
      fireEvent.click(button('Larger interface'))
    })
    mock.change.mockResolvedValue(settings({ zoom: 1 }))
    await act(async () => {
      fireEvent.click(button('Reset'))
    })
    expect(mock.change).toHaveBeenLastCalledWith({ zoom: 1 })
    expect(screen.getByText('100%')).toBeTruthy()
  })

  it('locks the button of an end', async () => {
    mock.read.mockResolvedValue(settings({ zoom: 0.5 }))
    await show()
    expect(button('Smaller interface').disabled).toBe(true)
    expect(button('Larger interface').disabled).toBe(false)
    cleanup()
    mock.read.mockResolvedValue(settings({ zoom: 2 }))
    await show()
    expect(button('Larger interface').disabled).toBe(true)
    expect(button('Smaller interface').disabled).toBe(false)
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
    [
      awakeState({ holding: true, reason: 'holdingPending' }),
      'Keeping this computer awake: more work is about to run',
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

const TOGGLE = 'Show or hide Termote'
const NEXT = 'Next waiting agent'
const changeButton = (name: string) =>
  screen.getByRole('button', {
    name: `Change the key of ${name}`,
  }) as HTMLButtonElement
const press = (init: KeyboardEventInit) =>
  act(async () => {
    fireEvent.keyDown(window, init)
  })

describe('DesktopAppSection: global shortcuts', () => {
  it('shows both without a key at first', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    expect(screen.getByText('Global shortcuts')).toBeTruthy()
    expect(screen.getAllByText('Not set')).toHaveLength(2)
    expect(changeButton(TOGGLE).disabled).toBe(false)
    expect(changeButton(NEXT).disabled).toBe(false)
    expect(screen.queryByRole('button', { name: /^Remove the key/ })).toBeNull()
    expect(screen.queryByRole('note')).toBeNull()
  })

  it('records the next key pressed with a modifier', async () => {
    mock.read.mockResolvedValue(settings())
    mock.shortcut.mockResolvedValue(
      settings({
        shortcuts: { toggle: 'Mod+Shift+P', nextWaiting: '' },
        shortcutState: { toggle: 'active', nextWaiting: 'none' },
      }),
    )
    await show()
    fireEvent.click(changeButton(TOGGLE))
    expect(changeButton(TOGGLE).textContent).toBe('Press keys…')
    // A modifier alone waits for the key
    await press({ code: 'ShiftLeft', key: 'Shift', shiftKey: true })
    expect(screen.queryByRole('alert')).toBeNull()
    // A key without one, or with Shift only, is refused here
    await press({ code: 'KeyP', key: 'p' })
    expect(screen.getByRole('alert').textContent).toBe(
      'Use Ctrl or Win with a key',
    )
    await press({ code: 'F5', key: 'F5' })
    await press({ code: 'F5', key: 'F5', shiftKey: true, ctrlKey: false })
    expect(mock.shortcut).not.toHaveBeenCalled()
    await press({ code: 'KeyP', key: 'P', ctrlKey: true, shiftKey: true })
    expect(mock.shortcut).toHaveBeenCalledWith('toggle', 'Mod+Shift+P')
    expect(screen.getByText('Ctrl+Shift+P')).toBeTruthy()
    expect(changeButton(TOGGLE).textContent).toBe('Change')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('gives up on Escape, or on the button again', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    fireEvent.click(changeButton(NEXT))
    await press({ code: 'Escape', key: 'Escape' })
    expect(changeButton(NEXT).textContent).toBe('Change')
    fireEvent.click(changeButton(NEXT))
    fireEvent.click(changeButton(NEXT))
    expect(changeButton(NEXT).textContent).toBe('Change')
    await press({ code: 'KeyN', key: 'n', ctrlKey: true })
    expect(mock.shortcut).not.toHaveBeenCalled()
  })

  it('says why the app did not keep a key', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    for (const [err, text] of [
      ['taken', 'Another app uses this key; the previous key stays.'],
      ['bad', 'This key cannot be a global shortcut.'],
      ['failed', 'The desktop app did not answer. Try again.'],
    ] as const) {
      mock.shortcut.mockResolvedValueOnce(err)
      fireEvent.click(changeButton(NEXT))
      await press({ code: 'KeyN', key: 'n', ctrlKey: true, altKey: true })
      expect(screen.getByRole('alert').textContent).toBe(text)
    }
  })

  it('removes a key, and shows what the app says of each', async () => {
    mock.read.mockResolvedValue(
      settings({
        shortcuts: { toggle: 'Mod+Shift+Space', nextWaiting: 'Mod+Alt+N' },
        shortcutState: { toggle: 'taken', nextWaiting: 'refused' },
      }),
    )
    mock.shortcut.mockResolvedValue(settings())
    await show()
    expect(
      screen.getByText(
        'Another app or the system uses this key. Choose another.',
      ),
    ).toBeTruthy()
    expect(
      screen.getByText('Your desktop did not grant this shortcut.'),
    ).toBeTruthy()
    fireEvent.click(changeButton(NEXT))
    await act(async () => {
      fireEvent.click(
        screen.getByRole('button', { name: `Remove the key of ${NEXT}` }),
      )
    })
    expect(mock.shortcut).toHaveBeenCalledWith('nextWaiting', '')
    expect(changeButton(NEXT).textContent).toBe('Change')
    expect(screen.getAllByText('Not set')).toHaveLength(2)
  })

  it('writes keys the macOS way there', async () => {
    mock.read.mockResolvedValue(
      settings({
        platform: 'darwin',
        shortcuts: { toggle: 'Mod+Shift+P', nextWaiting: '' },
      }),
    )
    await show()
    expect(screen.getByText('⇧⌘P')).toBeTruthy()
    fireEvent.click(changeButton(NEXT))
    await press({ code: 'KeyN', key: 'n', altKey: true })
    expect(screen.getByRole('alert').textContent).toBe('Use ⌘ or ⌃ with a key')
  })

  it('tells that the desktop decides the key, or that none can be had', async () => {
    mock.read.mockResolvedValue(settings({ shortcutMode: 'portal' }))
    await show()
    expect(screen.getByRole('note').textContent).toMatch(
      /Your desktop decides the final key/,
    )
    cleanup()
    mock.read.mockResolvedValue(settings({ shortcutMode: 'unsupported' }))
    await show()
    expect(screen.getByRole('note').textContent).toBe(
      'This desktop does not let apps have global shortcuts.',
    )
    expect(changeButton(TOGGLE).disabled).toBe(true)
  })

  it('leaves a key answered after the section closed alone', async () => {
    mock.read.mockResolvedValue(settings())
    let answer: (s: DesktopAppSettingsError) => void = () => {}
    mock.shortcut.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve
      }),
    )
    await show()
    fireEvent.click(changeButton(TOGGLE))
    await press({ code: 'KeyT', key: 't', ctrlKey: true })
    expect(changeButton(TOGGLE).disabled).toBe(true)
    cleanup()
    await act(async () => {
      answer('taken')
    })
    expect(screen.queryByRole('alert')).toBeNull()
  })
})

describe('DesktopAppSection: open at login', () => {
  const LAUNCH = 'Open Termote when you log in'
  const launchSwitch = () =>
    screen.getByRole('switch', { name: LAUNCH }) as HTMLButtonElement

  it('turns it on and off, off by default', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    expect(launchSwitch().getAttribute('aria-checked')).toBe('false')
    expect(launchSwitch().disabled).toBe(false)
    expect(screen.getByText(/It starts hidden in the tray/)).toBeTruthy()
    mock.change.mockResolvedValue(
      settings({ launchAtLogin: true, launchAtLoginState: 'on' }),
    )
    await act(async () => {
      fireEvent.click(launchSwitch())
    })
    expect(mock.change).toHaveBeenLastCalledWith({ launchAtLogin: true })
    expect(launchSwitch().getAttribute('aria-checked')).toBe('true')
    expect(screen.queryByRole('note')).toBeNull()
  })

  it('says how it starts on macOS and without a tray', async () => {
    mock.read.mockResolvedValue(
      settings({
        platform: 'darwin',
        launchAtLogin: true,
        launchAtLoginState: 'unverified',
      }),
    )
    await show()
    expect(screen.getByText(/It starts hidden in the Dock/)).toBeTruthy()
    expect(launchSwitch().getAttribute('aria-checked')).toBe('true')
    expect(screen.getByRole('note').textContent).toContain('Login Items')
    cleanup()
    mock.read.mockResolvedValue(
      settings({ platform: 'linux', closeAvailable: false }),
    )
    render(<DesktopAppSection />)
    await act(async () => {})
    expect(screen.getByText(/It starts minimised/)).toBeTruthy()
  })

  it('locks the switch when Windows turned it off, and opens its settings', async () => {
    mock.read.mockResolvedValue(
      settings({
        launchAtLoginState: 'disabledBySystem',
        startupSettings: true,
      }),
    )
    await show()
    expect(launchSwitch().disabled).toBe(true)
    expect(launchSwitch().getAttribute('aria-checked')).toBe('false')
    expect(screen.getByRole('note').textContent).toContain(
      "Windows' startup apps",
    )
    mock.change.mockResolvedValue(
      settings({
        launchAtLoginState: 'disabledBySystem',
        startupSettings: true,
      }),
    )
    await act(async () => {
      fireEvent.click(
        screen.getByRole('button', { name: 'Open startup settings' }),
      )
    })
    expect(mock.change).toHaveBeenLastCalledWith({ openStartupSettings: true })
  })

  it.each([
    [true, 'true'],
    [false, 'false'],
  ] as const)(
    "locks the switch the organization's policy set (on: %s)",
    async (on, checked) => {
      mock.read.mockResolvedValue(
        settings({
          launchAtLogin: on,
          launchAtLoginState: 'managedByPolicy',
          startupSettings: true,
        }),
      )
      await show()
      expect(launchSwitch().disabled).toBe(true)
      expect(launchSwitch().getAttribute('aria-checked')).toBe(checked)
      expect(screen.getByRole('note').textContent).toBe(
        'Your organization manages this setting.',
      )
      expect(
        screen.queryByRole('button', { name: 'Open startup settings' }),
      ).toBeNull()
    },
  )

  it("names the desktop's autostart settings on Linux, with no button", async () => {
    mock.read.mockResolvedValue(
      settings({ platform: 'linux', launchAtLoginState: 'disabledBySystem' }),
    )
    await show()
    expect(screen.getByRole('note').textContent).toContain(
      "desktop's autostart settings",
    )
    expect(
      screen.queryByRole('button', { name: 'Open startup settings' }),
    ).toBeNull()
  })

  it.each([
    ['dev', 'development build'],
    ['dmg', 'disk image'],
    ['translocated', 'Applications folder'],
    ['extracted', 'AppImage itself'],
    ['temp', 'temporary folder'],
    ['store', 'Microsoft Store'],
  ] as const)('says why a copy cannot: %s', async (reason, text) => {
    mock.read.mockResolvedValue(
      settings({
        launchAtLoginState: 'unavailable',
        launchAtLoginReason: reason,
      }),
    )
    await show()
    expect(launchSwitch().disabled).toBe(true)
    expect(screen.getByRole('note').textContent).toContain(text)
  })

  it('says nothing more when unavailable without a reason', async () => {
    mock.read.mockResolvedValue(settings({ launchAtLoginState: 'unavailable' }))
    await show()
    expect(launchSwitch().disabled).toBe(true)
    expect(screen.queryByRole('note')).toBeNull()
  })
})

describe('DesktopAppSection termote:// links', () => {
  const USE = 'Open termote:// links with this copy'
  const REMOVE = 'Stop opening them'

  beforeEach(() => {
    mock.read.mockReset()
    mock.change.mockReset()
  })

  it('shows nothing for a copy that cannot be registered', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    expect(screen.queryByText('termote:// links')).toBeNull()
  })

  it('says the installer set them up, with no button', async () => {
    mock.read.mockResolvedValue(settings({ linkHandler: 'installed' }))
    await show()
    expect(screen.getByText('termote:// links')).toBeTruthy()
    expect(screen.getByText('Set up by the installer.')).toBeTruthy()
    expect(screen.queryByRole('button', { name: USE })).toBeNull()
    expect(screen.queryByRole('button', { name: REMOVE })).toBeNull()
  })

  it.each([
    ['none', ''],
    ['other', 'Another app opens them now.'],
  ] as const)('registers this copy (%s)', async (h, status) => {
    mock.read.mockResolvedValue(settings({ linkHandler: h }))
    await show()
    if (status) expect(screen.getByText(status)).toBeTruthy()
    mock.change.mockResolvedValue(settings({ linkHandler: 'this' }))
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: USE }))
    })
    expect(mock.change).toHaveBeenLastCalledWith({ linkHandler: true })
    expect(screen.getByText('This copy opens them.')).toBeTruthy()
    expect(screen.getByRole('button', { name: REMOVE })).toBeTruthy()
  })

  it('removes the registration of this copy', async () => {
    mock.read.mockResolvedValue(settings({ linkHandler: 'this' }))
    await show()
    mock.change.mockResolvedValue(settings({ linkHandler: 'none' }))
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: REMOVE }))
    })
    expect(mock.change).toHaveBeenLastCalledWith({ linkHandler: false })
    expect(screen.getByRole('button', { name: USE })).toBeTruthy()
  })
})

describe('DesktopAppSection: download updates automatically', () => {
  const AUTO = 'Download updates automatically'
  const autoSwitch = () =>
    screen.getByRole('switch', { name: AUTO }) as HTMLButtonElement

  it('turns it off and on, on by default', async () => {
    updateCheck.app = { version: '2.40.0', canUpdate: true }
    mock.read.mockResolvedValue(settings())
    await show()
    expect(autoSwitch().getAttribute('aria-checked')).toBe('true')
    expect(screen.getByText(/waits for you to restart/)).toBeTruthy()
    mock.change.mockResolvedValue(settings({ autoDownloadUpdates: false }))
    await act(async () => {
      fireEvent.click(autoSwitch())
    })
    expect(mock.change).toHaveBeenLastCalledWith({ autoDownloadUpdates: false })
    expect(autoSwitch().getAttribute('aria-checked')).toBe('false')
    mock.change.mockResolvedValue(settings())
    await act(async () => {
      fireEvent.click(autoSwitch())
    })
    expect(mock.change).toHaveBeenLastCalledWith({ autoDownloadUpdates: true })
  })

  it('is hidden where the app does not update itself', async () => {
    for (const app of [
      null,
      { version: '2.40.0', canUpdate: false },
      { version: '2.40.0', canUpdate: true, store: true },
    ]) {
      updateCheck.app = app
      mock.read.mockResolvedValue(settings())
      await show()
      expect(screen.queryByRole('switch', { name: AUTO })).toBeNull()
      cleanup()
    }
  })
})

describe('DesktopAppSection: debug mode', () => {
  const DEBUG = 'Debug mode'
  const debugSwitch = () =>
    screen.getByRole('switch', { name: DEBUG }) as HTMLButtonElement

  it('turns it on and off, off by default, and says it turns itself off', async () => {
    mock.read.mockResolvedValue(settings())
    await show()
    expect(debugSwitch().getAttribute('aria-checked')).toBe('false')
    expect(screen.getByText(/Turns off by itself after 24 hours/)).toBeTruthy()
    mock.change.mockResolvedValue(settings({ debug: true }))
    await act(async () => {
      fireEvent.click(debugSwitch())
    })
    expect(mock.change).toHaveBeenLastCalledWith({ debug: true })
    expect(debugSwitch().getAttribute('aria-checked')).toBe('true')
    mock.change.mockResolvedValue(settings())
    await act(async () => {
      fireEvent.click(debugSwitch())
    })
    expect(mock.change).toHaveBeenLastCalledWith({ debug: false })
  })

  it('says when this run turned it on by itself', async () => {
    for (const [run, text] of [
      ['env', /started with TERMOTE_DESKTOP_DEBUG=1/],
      ['flag', /started with --debug/],
    ] as const) {
      mock.read.mockResolvedValue(settings({ debugRun: run }))
      await show()
      expect(screen.getByText(text)).toBeTruthy()
      cleanup()
    }
  })
})
