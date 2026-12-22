import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { DispatchGate, DispatchState } from '../hooks/use-mux-api'

const { mockFetch, mockSave } = vi.hoisted(() => ({
  mockFetch: vi.fn(),
  mockSave: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchDispatch: () => mockFetch(),
  saveDispatch: (...a: unknown[]) => mockSave(...a),
}))

import {
  type OpenMachine,
  OpenMachineContext,
} from '../contexts/open-machine-context'
import { RequestError } from '../hooks/use-mux-api'
import { I18nContext } from '../i18n/i18n-context'
import { setCurrentMachineForTest } from '../utils/api-base'
import { DispatchSettingsSection } from './dispatch-settings-section'

const SETTINGS = {
  enabled: false,
  maxWorking: 2,
  cpuPercent: 70,
  memPercent: 80,
  planPercent: 90,
}

const state = (
  over: Partial<DispatchState> = {},
  gate: Partial<DispatchGate> = {},
): DispatchState => ({
  settings: SETTINGS,
  gate: { enabled: false, open: false, reason: 'off', working: 0, ...gate },
  canGrant: true,
  ...over,
})

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const NAME = 'Start approved jobs on their own'

describe('DispatchSettingsSection', () => {
  it('says a failed first read, and tries it again', async () => {
    mockFetch.mockRejectedValueOnce(new Error('x'))
    mockFetch.mockRejectedValueOnce(
      new RequestError(502, 'machine_offline', 'x'),
    )
    mockFetch.mockResolvedValueOnce(state())
    const { container } = render(<DispatchSettingsSection />)
    expect(container).toBeEmptyDOMElement()
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not read the Automation settings',
    )
    const retry = () =>
      act(async () =>
        fireEvent.click(screen.getByRole('button', { name: 'Try again' })),
      )
    await retry()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'This machine does not answer',
    )
    await retry()
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.getByRole('switch', { name: NAME })).toBeInTheDocument()
  })

  it('takes only the last of two first reads that overlap', async () => {
    const answers: { ok: (s: DispatchState) => void; no: () => void }[] = []
    mockFetch.mockImplementation(
      () =>
        new Promise((ok, no) =>
          answers.push({ ok, no: () => no(new Error('x')) }),
        ),
    )
    const ui = (locale: 'en' | 'vi') => (
      <I18nContext value={{ appLocale: locale, tourLocale: locale }}>
        <DispatchSettingsSection />
      </I18nContext>
    )
    const { rerender } = render(ui('en'))
    rerender(ui('vi'))
    rerender(ui('en'))
    expect(answers).toHaveLength(3)
    await act(async () =>
      answers[2].ok(state({ settings: { ...SETTINGS, maxWorking: 5 } })),
    )
    await act(async () => answers[0].ok(state()))
    await act(async () => answers[1].no())
    expect(screen.getByLabelText('Job agents working at once')).toHaveValue(5)
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('turns it on with the thresholds as typed', async () => {
    mockFetch.mockResolvedValue(state())
    const on = state(
      { settings: { ...SETTINGS, enabled: true } },
      { enabled: true, open: true, reason: undefined, planUnknown: true },
    )
    mockSave.mockResolvedValue(on)
    render(<DispatchSettingsSection />)
    const sw = await screen.findByRole('switch', { name: NAME })
    expect(screen.getByRole('status')).toHaveTextContent(
      'Off: no job starts on its own',
    )
    await act(async () => fireEvent.click(sw))
    expect(mockSave).toHaveBeenCalledWith(
      { ...SETTINGS, enabled: true },
      SETTINGS,
    )
    expect(screen.getByRole('status')).toHaveTextContent(/The machine has room/)
    expect(screen.getByText(/No plan limits reading/)).toBeInTheDocument()
    expect(screen.getByText('Saved')).toBeInTheDocument()
  })

  it('saves a threshold, and shows a refusal', async () => {
    mockFetch.mockResolvedValue(state())
    mockSave.mockRejectedValueOnce(
      new RequestError(400, 'dispatch_invalid', 'x'),
    )
    mockSave.mockRejectedValueOnce(new RequestError(403, 'run_user_only', 'x'))
    render(<DispatchSettingsSection />)
    const cpu = await screen.findByLabelText('Below CPU %')
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
    fireEvent.change(cpu, { target: { value: '5' } })
    const save = screen.getByRole('button', { name: 'Save' })
    await act(async () => fireEvent.click(save))
    expect(mockSave).toHaveBeenCalledWith(
      { ...SETTINGS, cpuPercent: 5 },
      SETTINGS,
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Running agents is 1 to 8',
    )
    fireEvent.change(cpu, { target: { value: '2.5' } })
    await act(async () => fireEvent.click(save))
    expect(mockSave).toHaveBeenLastCalledWith(
      { ...SETTINGS, cpuPercent: Number.NaN },
      SETTINGS,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Only you do this')
    expect(mockFetch).toHaveBeenCalledTimes(1)
  })

  it.each([
    [{ reason: 'unmeasured' }, "cannot measure the machine's load"],
    [{ reason: 'cpu', cpu: 81.5 }, 'CPU is at 81.5%'],
    [{ reason: 'memory', mem: 92 }, 'memory is at 92%'],
    [{ reason: 'working', working: 2 }, '2 job agents are working'],
    [{ reason: 'plan', plan: 95, planStale: true }, 'a plan limit is at 95%'],
    [{ reason: 'later' }, 'No job starts now'],
    [{ reason: undefined }, 'No job starts now'],
  ] as const)('says why the gate waits: %o', async (gate, text) => {
    mockFetch.mockResolvedValue(
      state(
        { settings: { ...SETTINGS, enabled: true } },
        { enabled: true, ...gate },
      ),
    )
    render(<DispatchSettingsSection />)
    expect(await screen.findByRole('status')).toHaveTextContent(text)
    if ('planStale' in gate)
      expect(screen.getByText(/reading is old/)).toBeInTheDocument()
  })

  it('says a server without a dispatcher runs none', async () => {
    mockFetch.mockRejectedValue(new RequestError(503, 'jobs_unavailable', 'x'))
    render(<DispatchSettingsSection />)
    expect(
      await screen.findByText(/runs on a native server only/),
    ).toBeInTheDocument()
    expect(screen.queryByRole('switch')).toBeNull()
  })

  it('switches off with the saved thresholds, a draft kept', async () => {
    const on = state(
      { settings: { ...SETTINGS, enabled: true } },
      { enabled: true, open: true, reason: undefined },
    )
    mockFetch.mockResolvedValue(on)
    mockSave.mockResolvedValue(state())
    render(<DispatchSettingsSection />)
    const cpu = await screen.findByLabelText('Below CPU %')
    fireEvent.change(cpu, { target: { value: '5' } })
    await act(async () =>
      fireEvent.click(screen.getByRole('switch', { name: NAME })),
    )
    expect(mockSave).toHaveBeenCalledWith(
      { ...SETTINGS, enabled: false },
      { ...SETTINGS, enabled: true },
    )
    expect(cpu).toHaveValue(5)
    expect(screen.getByRole('switch', { name: NAME })).not.toBeChecked()
    // Save sends the draft and shows what the server kept.
    fireEvent.change(cpu, { target: { value: '60' } })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Save' })),
    )
    expect(mockSave).toHaveBeenLastCalledWith(
      { ...SETTINGS, cpuPercent: 60 },
      SETTINGS,
    )
    expect(cpu).toHaveValue(70)
  })

  it('reads the settings and the gate again while open, drafts kept', async () => {
    vi.useFakeTimers()
    try {
      mockFetch.mockResolvedValueOnce(
        state(
          { settings: { ...SETTINGS, enabled: true } },
          { enabled: true, reason: 'cpu', cpu: 90 },
        ),
      )
      mockFetch.mockResolvedValueOnce(
        state(
          {
            settings: {
              ...SETTINGS,
              enabled: true,
              cpuPercent: 50,
              memPercent: 55,
            },
          },
          { enabled: true, open: true, reason: undefined },
        ),
      )
      mockFetch.mockRejectedValueOnce(new Error('offline'))
      render(<DispatchSettingsSection />)
      await act(async () => {})
      expect(screen.getByRole('status')).toHaveTextContent('CPU is at 90%')
      const cpu = screen.getByLabelText('Below CPU %')
      fireEvent.change(cpu, { target: { value: '60' } })
      await act(async () => {
        await vi.advanceTimersByTimeAsync(15_000)
      })
      expect(screen.getByRole('status')).toHaveTextContent(
        /The machine has room/,
      )
      expect(cpu).toHaveValue(60)
      expect(screen.getByLabelText('Below memory %')).toHaveValue(55)
      // The value saved elsewhere is told before Save goes over it
      expect(screen.getAllByText(/Changed elsewhere/)).toHaveLength(1)
      expect(cpu).toHaveAccessibleDescription('Changed elsewhere: now 50')
      // A failed refresh: the gate line is no longer shown as current
      await act(async () => {
        await vi.advanceTimersByTimeAsync(15_000)
      })
      expect(screen.getByRole('status')).toHaveTextContent(
        'Could not read this again: it may have changed since',
      )
      const now = { ...SETTINGS, enabled: true, cpuPercent: 50, memPercent: 55 }
      mockSave.mockResolvedValue(
        state({ settings: { ...now, cpuPercent: 60 } }, { enabled: true }),
      )
      await act(async () =>
        fireEvent.click(screen.getByRole('button', { name: 'Save' })),
      )
      expect(mockSave).toHaveBeenCalledWith({ ...now, cpuPercent: 60 }, now)
      expect(screen.queryByText(/Changed elsewhere/)).toBeNull()
      expect(screen.getByRole('status')).not.toHaveTextContent(
        /Could not read this again/,
      )
    } finally {
      vi.useRealTimers()
    }
  })

  it('leaves the settings to a signed-in browser', async () => {
    mockFetch.mockResolvedValue(state({ canGrant: false }))
    render(<DispatchSettingsSection />)
    const sw = await screen.findByRole('switch', { name: NAME })
    expect(sw).toBeDisabled()
    expect(screen.getByLabelText('Job agents working at once')).toBeDisabled()
    expect(
      screen.getByText(/Only a browser signed in to this server/),
    ).toBeInTheDocument()
  })
})

describe('DispatchSettingsSection, a save without a plain answer', () => {
  const ON = { ...SETTINGS, enabled: true }
  const flip = async () => {
    const sw = await screen.findByRole('switch', { name: NAME })
    await act(async () => fireEvent.click(sw))
    return sw
  }

  it.each([
    ['a timeout', new DOMException('timed out', 'TimeoutError')],
    ['a silent machine', new RequestError(504, 'machine_maybe_sent', 'x')],
    ['a proxy error page', new RequestError(524, '', 'x')],
    ['a failure of the server', new RequestError(500, '', 'x')],
  ])('reads the settings back after %s', async (_, err) => {
    mockFetch.mockResolvedValueOnce(state())
    mockFetch.mockResolvedValueOnce(state({ settings: ON }))
    mockSave.mockRejectedValue(err)
    render(<DispatchSettingsSection />)
    expect(await flip()).toBeChecked()
    expect(screen.getByText('Saved')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('shows what the server kept when it did not take the save', async () => {
    mockFetch.mockResolvedValue(state())
    mockSave.mockRejectedValue(new Error('offline'))
    render(<DispatchSettingsSection />)
    expect(await flip()).not.toBeChecked()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The save was not confirmed. These are the settings now',
    )
    expect(screen.queryByText('Saved')).toBeNull()
  })

  it('says it is not known when it cannot read them back', async () => {
    mockFetch.mockResolvedValueOnce(state())
    mockFetch.mockRejectedValue(new Error('offline'))
    mockSave.mockRejectedValue(new Error('offline'))
    render(<DispatchSettingsSection />)
    await flip()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'it is not known whether this was saved',
    )
  })

  it('shows the settings another device saved meanwhile, a draft kept', async () => {
    mockFetch.mockResolvedValue(state())
    mockSave.mockRejectedValue(
      new RequestError(409, 'dispatch_changed', 'x', {
        settings: { ...ON, memPercent: 55 },
      }),
    )
    render(<DispatchSettingsSection />)
    const cpu = await screen.findByLabelText('Below CPU %')
    fireEvent.change(cpu, { target: { value: '60' } })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Save' })),
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The settings changed meanwhile',
    )
    expect(screen.getByRole('switch', { name: NAME })).toBeChecked()
    expect(screen.getByLabelText('Below memory %')).toHaveValue(55)
    expect(cpu).toHaveValue(60)
  })

  it('settles an unknown save, then a Saved line, with later refreshes', async () => {
    vi.useFakeTimers()
    const refresh = () =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(15_000)
      })
    try {
      mockFetch.mockResolvedValueOnce(state())
      mockFetch.mockRejectedValueOnce(new Error('offline'))
      mockSave.mockRejectedValueOnce(new Error('offline'))
      render(<DispatchSettingsSection />)
      await act(async () => {})
      const sw = screen.getByRole('switch', { name: NAME })
      await act(async () => fireEvent.click(sw))
      expect(screen.getByRole('alert')).toHaveTextContent('it is not known')
      mockFetch.mockResolvedValueOnce(state())
      await refresh()
      expect(screen.getByRole('alert')).toHaveTextContent(
        'The save was not confirmed. These are the settings now',
      )
      mockSave.mockResolvedValueOnce(state({ settings: ON }))
      await act(async () => fireEvent.click(sw))
      mockFetch.mockResolvedValueOnce(state({ settings: ON }))
      await refresh()
      expect(screen.getByText('Saved')).toBeInTheDocument()
      mockFetch.mockResolvedValueOnce(state())
      await refresh()
      expect(sw).not.toBeChecked()
      expect(screen.queryByText('Saved')).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('drops a failed refresh begun before a save', async () => {
    vi.useFakeTimers()
    try {
      let fail = (_: Error) => {}
      mockFetch.mockResolvedValueOnce(state())
      mockFetch.mockReturnValueOnce(
        new Promise<DispatchState>((_, reject) => {
          fail = reject
        }),
      )
      mockSave.mockResolvedValue(state({ settings: ON }))
      render(<DispatchSettingsSection />)
      await act(async () => {})
      await act(async () => {
        await vi.advanceTimersByTimeAsync(15_000)
      })
      await act(async () =>
        fireEvent.click(screen.getByRole('switch', { name: NAME })),
      )
      await act(async () => fail(new Error('offline')))
      expect(screen.queryByText(/Could not read this again/)).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('drops a refresh begun before a save', async () => {
    vi.useFakeTimers()
    try {
      let answer = (_: DispatchState) => {}
      mockFetch.mockResolvedValueOnce(state())
      mockFetch.mockReturnValueOnce(
        new Promise<DispatchState>((resolve) => {
          answer = resolve
        }),
      )
      mockSave.mockResolvedValue(state({ settings: ON }))
      render(<DispatchSettingsSection />)
      await act(async () => {})
      await act(async () => {
        await vi.advanceTimersByTimeAsync(15_000)
      })
      const sw = screen.getByRole('switch', { name: NAME })
      await act(async () => fireEvent.click(sw))
      await act(async () => answer(state()))
      expect(sw).toBeChecked()
    } finally {
      vi.useRealTimers()
    }
  })
})

describe("DispatchSettingsSection, a machine's", () => {
  const ON = { ...SETTINGS, enabled: true }
  const onOpenUpdates = vi.fn()
  const show = (
    machine: Partial<OpenMachine> & { bridgeRuns?: boolean } = {},
  ) => {
    const { bridgeRuns = true, ...rest } = machine
    return render(
      <OpenMachineContext
        value={{
          caps: { clientSideSelect: false, copyMode: true, bridgeRuns },
          capsLoaded: true,
          label: 'Box',
          ...rest,
        }}
      >
        <DispatchSettingsSection machine="Box" onOpenUpdates={onOpenUpdates} />
      </OpenMachineContext>,
    )
  }
  const tooOld = 'Termote on Box is too old for this. Update it first'

  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.removeAttribute('open')
    })
    setCurrentMachineForTest('0123456789abcdef')
  })
  afterEach(() => setCurrentMachineForTest(''))

  it('asks by its name before turning it on, not off', async () => {
    mockFetch.mockResolvedValue(state())
    mockSave.mockResolvedValueOnce(state({ settings: ON }))
    mockSave.mockResolvedValueOnce(state())
    show()
    const sw = await screen.findByRole('switch', { name: NAME })
    expect(screen.getByText(/These are Box's settings/)).toBeInTheDocument()
    fireEvent.click(sw)
    expect(
      screen.getByRole('dialog', { name: 'Turn on Automation on Box?' }),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(mockSave).not.toHaveBeenCalled()
    fireEvent.click(sw)
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Turn on' })),
    )
    expect(mockSave).toHaveBeenCalledWith(ON, SETTINGS)
    expect(sw).toBeChecked()
    await act(async () => fireEvent.click(sw))
    expect(mockSave).toHaveBeenLastCalledWith(SETTINGS, ON)
    expect(sw).not.toBeChecked()
  })

  it('asks to update a machine too old for it, reading nothing', async () => {
    show({ bridgeRuns: false })
    expect(screen.getByText(tooOld)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Open its updates' }))
    expect(onOpenUpdates).toHaveBeenCalled()
    await act(async () => {})
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('shows nothing before the caps are read', async () => {
    show({ bridgeRuns: false, capsLoaded: false })
    await act(async () => {})
    expect(screen.queryByText(tooOld)).toBeNull()
    expect(screen.queryByRole('switch')).toBeNull()
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('knows an old machine by its refusal', async () => {
    mockFetch.mockRejectedValue(new RequestError(403, 'machine_forbidden', 'x'))
    show()
    expect(await screen.findByText(tooOld)).toBeInTheDocument()
  })

  it('says to sign in where the page came from', async () => {
    mockFetch.mockResolvedValue(state({ canGrant: false }))
    show()
    expect(await screen.findByRole('switch', { name: NAME })).toBeDisabled()
    expect(
      screen.getByText(/signed in to the Termote that opened this page/),
    ).toBeInTheDocument()
  })
})
