import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OverviewAccount, PlanLimitsStatus } from '../hooks/use-mux-api'

const { mockFetch, mockRefresh, mockConsent, overview } = vi.hoisted(() => ({
  mockFetch: vi.fn(),
  mockRefresh: vi.fn(),
  mockConsent: vi.fn(),
  overview: { accounts: [] as OverviewAccount[] },
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPlanLimits: () => mockFetch(),
  refreshPlanLimits: () => mockRefresh(),
  setPlanLimitsConsent: (...a: unknown[]) => mockConsent(...a),
}))
vi.mock('../hooks/use-agent-overview', () => ({
  useAgentOverview: () => ({
    panes: new Map(),
    accounts: overview.accounts,
    loaded: true,
    error: false,
  }),
}))

import { writeSettingsPatch } from '../hooks/use-settings'
import { PlanLimitsChip } from './plan-limits-chip'

const NOW = Date.now()
const at = (ms: number) => new Date(NOW + ms).toISOString()
const CLAUDE: OverviewAccount = {
  key: 'c',
  agent: 'claude',
  plan: 'max',
  email: 'demo@example.test',
  state: 'ok',
  source: 'statusline',
  updatedAt: at(-60_000),
  windows: [
    {
      usedPercent: 17,
      windowMinutes: 300,
      kind: 'session',
      resetsAt: at(3_600_000),
    },
    { usedPercent: 92, windowMinutes: 10080, kind: 'weekly' },
    { usedPercent: 63, windowMinutes: 10080, kind: 'weekly', model: 'Fable' },
  ],
}
const CODEX: OverviewAccount = {
  key: 'x',
  agent: 'codex',
  state: 'expired',
  source: 'api',
  updatedAt: at(-60_000),
  windows: [{ usedPercent: 10, windowMinutes: 10080 }],
}
const STATUS = (
  over: Partial<PlanLimitsStatus['consent']> = {},
  full = true,
): PlanLimitsStatus => ({
  os: 'linux',
  full,
  consent: {
    available: true,
    enabled: true,
    pendingDirs: [],
    dirs: [],
    ...over,
  },
  statusline: { available: true, installed: [] },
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
  overview.accounts = [CLAUDE, CODEX]
  mockFetch.mockResolvedValue(STATUS())
  mockRefresh.mockResolvedValue(undefined)
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
  writeSettingsPatch({ planLimitsMode: 'used', planLimitsWindow: 'weekly' })
})

const chip = () => screen.getByTestId('plan-limits-chip')

describe('PlanLimitsChip', () => {
  it("shows each agent's weekly window used, coloured by the fullest", () => {
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    expect(chip()).toHaveAccessibleName(
      'Plan limits: Claude Code Weekly 92% used, Codex Weekly 10% used',
    )
    expect(chip()).toHaveAttribute('data-level', 'danger')
    expect(chip()).toHaveTextContent('92%')
  })

  it('shows the share left, or the session window, as Settings says', () => {
    writeSettingsPatch({
      planLimitsMode: 'remaining',
      planLimitsWindow: 'session',
    })
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    expect(chip()).toHaveAccessibleName(
      'Plan limits: Claude Code Session 83% left',
    )
    expect(chip()).toHaveTextContent('83% left')
  })

  it('hides when plan limits are off or there is no account', () => {
    writeSettingsPatch({ planLimitsMode: 'off' })
    const { unmount } = render(
      <PlanLimitsChip variant="full" pollInterval={5000} />,
    )
    expect(screen.queryByTestId('plan-limits-chip')).toBeNull()
    unmount()
    writeSettingsPatch({ planLimitsMode: 'used' })
    overview.accounts = []
    render(<PlanLimitsChip variant="rail" pollInterval={5000} />)
    expect(screen.queryByTestId('plan-limits-chip')).toBeNull()
  })

  it.each(['full', 'rail', 'header'] as const)(
    'opens the popover from the %s chip',
    async (variant) => {
      render(<PlanLimitsChip variant={variant} pollInterval={5000} />)
      await act(async () => fireEvent.click(chip()))
      const pop = screen.getByRole('dialog', { name: 'Plan limits' })
      expect(pop).toHaveTextContent('Weekly · Fable')
      expect(pop).toHaveTextContent('demo@example.test')
      expect(pop).toHaveTextContent('Signed out: open Codex to sign in again')
      expect(pop).toHaveTextContent('from the status line')
      expect(pop).toHaveTextContent('resets in')
    },
  )

  it('refreshes, and closes on Escape with the focus back on the chip', async () => {
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const pop = screen.getByRole('dialog', { name: 'Plan limits' })
    await act(async () =>
      fireEvent.click(within(pop).getByRole('button', { name: 'Refresh' })),
    )
    expect(mockRefresh).toHaveBeenCalled()
    fireEvent.keyDown(pop, { key: 'Escape' })
    expect(screen.queryByRole('dialog', { name: 'Plan limits' })).toBeNull()
    expect(chip()).toHaveFocus()
  })

  it('keeps Tab inside the popover', async () => {
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const pop = screen.getByRole('dialog', { name: 'Plan limits' })
    const refresh = within(pop).getByRole('button', { name: 'Refresh' })
    refresh.focus()
    fireEvent.keyDown(pop, { key: 'Tab' })
    expect(refresh).toHaveFocus()
  })

  it('confirms a pane directory, full devices only', async () => {
    mockFetch.mockResolvedValue(
      STATUS({
        pendingDirs: [
          { key: 'p1', agent: 'claude', name: '/home/u/work-claude' },
        ],
      }),
    )
    mockConsent.mockResolvedValue(STATUS())
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const row = await screen.findByTestId('plan-limits-pending')
    expect(row).toHaveTextContent('Not confirmed: /home/u/work-claude')
    await act(async () =>
      fireEvent.click(within(row).getByRole('button', { name: 'Confirm' })),
    )
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Read this directory' }),
      ),
    )
    expect(mockConsent).toHaveBeenCalledWith(true, ['p1'])
  })

  it('shows a view-only device the pending directory without a path or a confirm', async () => {
    mockFetch.mockResolvedValue(
      STATUS({ pendingDirs: [{ key: 'p1', agent: 'claude' }] }, false),
    )
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const row = await screen.findByTestId('plan-limits-pending')
    expect(row).toHaveTextContent('A pane uses another Claude Code directory')
    expect(within(row).queryByRole('button')).toBeNull()
  })
})
