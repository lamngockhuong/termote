import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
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

import { RequestError } from '../hooks/use-mux-api'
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
  it('shows nothing until read, or when the read fails', async () => {
    mockFetch.mockRejectedValue(new Error('x'))
    const { container } = render(<DispatchSettingsSection />)
    await act(async () => {})
    expect(container).toBeEmptyDOMElement()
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
    expect(mockSave).toHaveBeenCalledWith({ ...SETTINGS, enabled: true })
    expect(screen.getByRole('status')).toHaveTextContent(/The machine has room/)
    expect(screen.getByText(/No plan limits reading/)).toBeInTheDocument()
    expect(screen.getByText('Saved')).toBeInTheDocument()
  })

  it('saves a threshold, and shows a refusal', async () => {
    mockFetch.mockResolvedValue(state())
    mockSave.mockRejectedValueOnce(
      new RequestError(400, 'dispatch_invalid', 'x'),
    )
    mockSave.mockRejectedValueOnce(new Error('offline'))
    render(<DispatchSettingsSection />)
    const cpu = await screen.findByLabelText('Below CPU %')
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
    fireEvent.change(cpu, { target: { value: '5' } })
    const save = screen.getByRole('button', { name: 'Save' })
    await act(async () => fireEvent.click(save))
    expect(mockSave).toHaveBeenCalledWith({ ...SETTINGS, cpuPercent: 5 })
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Running agents is 1 to 8',
    )
    fireEvent.change(cpu, { target: { value: '2.5' } })
    await act(async () => fireEvent.click(save))
    expect(mockSave).toHaveBeenLastCalledWith({
      ...SETTINGS,
      cpuPercent: Number.NaN,
    })
    expect(screen.getByRole('alert')).toHaveTextContent('Could not save')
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
    expect(mockSave).toHaveBeenCalledWith({ ...SETTINGS, enabled: false })
    expect(cpu).toHaveValue(5)
    expect(screen.getByRole('switch', { name: NAME })).not.toBeChecked()
    // Save sends the draft and shows what the server kept.
    fireEvent.change(cpu, { target: { value: '60' } })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Save' })),
    )
    expect(mockSave).toHaveBeenLastCalledWith({ ...SETTINGS, cpuPercent: 60 })
    expect(cpu).toHaveValue(70)
  })

  it('reads the gate again while open, drafts kept', async () => {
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
          { settings: { ...SETTINGS, enabled: true, cpuPercent: 50 } },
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
      await act(async () => {
        await vi.advanceTimersByTimeAsync(15_000)
      })
      expect(screen.getByRole('status')).toHaveTextContent(
        /The machine has room/,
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
