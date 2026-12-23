import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  HostStats,
  OverviewAccount,
  OverviewPane,
  PlanLimitsStatus,
} from '../hooks/use-mux-api'

const { mockFetch, agentReads, paneReads, hostReads, state } = vi.hoisted(
  () => ({
    mockFetch: vi.fn(),
    agentReads: vi.fn(),
    paneReads: vi.fn(),
    hostReads: vi.fn(),
    state: {
      accounts: [] as OverviewAccount[],
      panes: [] as OverviewPane[],
      stats: undefined as HostStats | undefined,
    },
  }),
)
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPlanLimits: () => mockFetch(),
}))
vi.mock('../hooks/use-agent-overview', () => ({
  useOverviewAccounts: (...a: unknown[]) => {
    agentReads(...a)
    return { accounts: state.accounts, panes: new Map(), loaded: true }
  },
}))
vi.mock('../hooks/use-pane-overview', () => ({
  usePaneOverview: (...a: unknown[]) => {
    paneReads(...a)
    // The accounts come only when the limits are asked for, as the server
    // sends them
    return a[2]
      ? { panes: state.panes, accounts: a[3] ? state.accounts : undefined }
      : undefined
  },
}))
vi.mock('../hooks/use-host-stats', () => ({
  useHostStats: (on: boolean) => {
    hostReads(on)
    return on ? state.stats : undefined
  },
}))

import { writeSettingsPatch } from '../hooks/use-settings'
import { HeaderStatusMenu } from './header-status-menu'

const NOW = Date.now()
const at = (ms: number) => new Date(NOW + ms).toISOString()
const CODEX: OverviewAccount = {
  key: 'k1',
  agent: 'codex',
  updatedAt: at(-60_000),
  windows: [{ usedPercent: 95, windowMinutes: 10080 }],
}
const PANE: OverviewPane = {
  paneId: 'p1',
  key: 'p1',
  accountKey: 'k1',
  usage: {
    contextTokens: 144_000,
    contextWindow: 200_000,
    contextPercent: 72,
    exact: true,
  },
}
const GB = 1024 ** 3
const STATS: HostStats = {
  scope: 'host',
  cpu: { percent: 23, count: 8 },
  load: [1, 1, 1],
  memory: { total: 16 * GB, used: 9.8 * GB, percent: 61, approx: false },
  swap: null,
  disks: [],
  battery: null,
  sampledAt: '2026-11-01T00:00:00Z',
  history: [],
}
const STATUS: PlanLimitsStatus = {
  os: 'linux',
  full: true,
  consent: { available: true, enabled: true, pendingDirs: [], dirs: [] },
  statusline: { available: true, installed: [] },
}

const button = () => screen.getByTestId('header-status-menu')
const popover = () => screen.queryByRole('dialog', { name: 'Status' })

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  })
  state.accounts = [CODEX]
  state.panes = [PANE]
  state.stats = STATS
  mockFetch.mockResolvedValue(STATUS)
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
  writeSettingsPatch({
    planLimitsMode: 'used',
    showHostChip: true,
    showUsageChip: true,
  })
})

describe('HeaderStatusMenu', () => {
  it('puts the host, the pane and the plan limits behind one button', async () => {
    const onOpenPane = vi.fn()
    render(
      <HeaderStatusMenu
        paneId="p1"
        hasAgent
        pollInterval={5000}
        onOpenPane={onOpenPane}
      />,
    )
    // Coloured by the fullest: the 95% weekly window
    expect(button()).toHaveAttribute('data-level', 'danger')
    expect(button()).toHaveAccessibleName(
      'Status: Host: CPU 23%, RAM 61%; Agent usage: context 72%, Codex 7d limit 95%; Plan limits',
    )
    await act(async () => fireEvent.click(button()))
    const pop = popover() as HTMLElement
    expect(pop).toHaveTextContent('CPU 23%, RAM 61%')
    expect(pop).toHaveTextContent('ctx 72% · 7d 95%')
    expect(
      within(pop).getByRole('button', { name: 'Refresh' }),
    ).toBeInTheDocument()
    expect(mockFetch).toHaveBeenCalled()
    fireEvent.click(
      within(pop).getByRole('button', { name: /^Agent usage: .*overview$/ }),
    )
    expect(onOpenPane).toHaveBeenCalledWith('p1')
    expect(popover()).toBeNull()
  })

  it('closes on a second tap on the button, not opening again', async () => {
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    await act(async () => {
      fireEvent.pointerDown(button())
      fireEvent.click(button())
    })
    expect(popover()).not.toBeNull()
    // A real tap: pointerdown on the button, then its click
    await act(async () => {
      fireEvent.pointerDown(button())
      fireEvent.click(button())
    })
    expect(popover()).toBeNull()
    expect(button()).toHaveAttribute('aria-expanded', 'false')
  })

  it('opens the Host sheet from its row', async () => {
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    await act(async () => fireEvent.click(button()))
    fireEvent.click(
      screen.getByRole('button', { name: /^Host: .*Open the host details$/ }),
    )
    expect(popover()).toBeNull()
    const sheet = screen.getByRole('dialog', { name: 'Host' })
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog', { name: 'Host' })).toBeNull()
  })

  it('shows the pane usage without a link when nothing opens it', async () => {
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    await act(async () => fireEvent.click(button()))
    expect(
      screen.getByRole('note', { name: /^Agent usage: context 72%/ }),
    ).toBeInTheDocument()
  })

  it('closes on the button again', async () => {
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    await act(async () => fireEvent.click(button()))
    expect(popover()).not.toBeNull()
    fireEvent.click(button())
    expect(popover()).toBeNull()
  })

  it('keeps Tab on the popover when nothing in it takes the focus', async () => {
    // The pane's usage alone, with nothing to open
    writeSettingsPatch({ showHostChip: false })
    state.accounts = []
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    await act(async () => fireEvent.click(button()))
    const pop = popover() as HTMLElement
    expect(pop).toHaveFocus()
    expect(fireEvent.keyDown(pop, { key: 'Tab' })).toBe(true)
    expect(pop).toHaveFocus()
  })

  it('closes on Escape with the focus back on the button', async () => {
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    await act(async () => fireEvent.click(button()))
    fireEvent.keyDown(popover() as HTMLElement, { key: 'Escape' })
    expect(popover()).toBeNull()
    expect(button()).toHaveFocus()
  })

  it('reads no plan limits when they are off', async () => {
    writeSettingsPatch({ planLimitsMode: 'off' })
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    expect(agentReads).not.toHaveBeenCalled()
    // The pane's overview is read without the limits
    expect(paneReads).toHaveBeenCalledWith('p1', 5000, true, false)
    // The context alone colours it (72%), not the 95% limit
    expect(button()).toHaveAttribute('data-level', 'warning')
    await act(async () => fireEvent.click(button()))
    expect(popover()).not.toHaveTextContent('Plan limits')
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('leaves out what Settings turn off, and hides with nothing to show', () => {
    writeSettingsPatch({ showHostChip: false, showUsageChip: false })
    state.accounts = []
    render(<HeaderStatusMenu paneId="p1" hasAgent pollInterval={5000} />)
    expect(screen.queryByTestId('header-status-menu')).toBeNull()
    expect(hostReads).toHaveBeenLastCalledWith(false)
    expect(paneReads).toHaveBeenLastCalledWith('p1', 5000, false, true)
  })

  it('shows for the host alone, without an agent in the pane', async () => {
    state.accounts = []
    render(<HeaderStatusMenu paneId="p1" pollInterval={5000} />)
    expect(button()).toHaveAccessibleName('Status: Host: CPU 23%, RAM 61%')
    await act(async () => fireEvent.click(button()))
    expect(screen.queryByRole('button', { name: 'Refresh' })).toBeNull()
  })
})
