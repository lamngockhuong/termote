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

const { mockFetch, mockRefresh, mockConsent, overview, overviewReads } =
  vi.hoisted(() => ({
    mockFetch: vi.fn(),
    mockRefresh: vi.fn(),
    mockConsent: vi.fn(),
    overview: {
      accounts: [] as OverviewAccount[],
      loading: [] as OverviewAccount['agent'][],
    },
    overviewReads: vi.fn(),
  }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPlanLimits: () => mockFetch(),
  refreshPlanLimits: () => mockRefresh(),
  setPlanLimitsConsent: (...a: unknown[]) => mockConsent(...a),
}))
vi.mock('../hooks/use-agent-overview', () => ({
  useAgentOverview: (...a: unknown[]) => ({
    ...overviewReads(...a),
    panes: new Map(),
    accounts: overview.accounts,
    accountsLoading: overview.loading,
    loaded: true,
    error: false,
  }),
}))

import { PlanLimitsError } from '../hooks/use-mux-api'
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
  overview.loading = []
  mockFetch.mockResolvedValue(STATUS())
  mockRefresh.mockResolvedValue(undefined)
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
  writeSettingsPatch({ planLimitsMode: 'used', planLimitsWindow: 'weekly' })
})

const chip = () => screen.getByTestId('plan-limits-chip')
const popover = () => screen.queryByRole('dialog', { name: 'Plan limits' })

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

  it('shows a loading frame while the server asks for the limits', () => {
    overview.accounts = []
    overview.loading = ['claude', 'codex']
    for (const variant of ['full', 'rail', 'header'] as const) {
      const { unmount } = render(
        <PlanLimitsChip variant={variant} pollInterval={5000} />,
      )
      expect(chip()).toHaveAccessibleName('Plan limits: loading')
      expect(chip()).toHaveAttribute('aria-busy', 'true')
      unmount()
    }
  })

  it('shows a loading row for an agent still being asked beside the others', () => {
    overview.accounts = [CODEX]
    overview.loading = ['claude', 'codex']
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    const rows = chip().querySelectorAll('[data-agent]')
    expect([...rows].map((r) => r.getAttribute('data-agent'))).toEqual([
      'claude',
      'codex',
    ])
    expect(rows[0]).toHaveAttribute('data-loading', 'true')
    expect(rows[1]).not.toHaveAttribute('data-loading')
  })

  it('shows the loading rows in the popover too', () => {
    overview.accounts = []
    overview.loading = ['claude']
    render(<PlanLimitsChip variant="header" pollInterval={5000} />)
    fireEvent.click(chip())
    const pop = popover()
    expect(pop).not.toBeNull()
    expect(
      within(pop as HTMLElement).getByRole('status', {
        name: 'Loading plan limits',
      }),
    ).toBeInTheDocument()
  })

  it('hides when plan limits are off or there is no account', () => {
    writeSettingsPatch({ planLimitsMode: 'off' })
    overviewReads.mockClear()
    const { unmount } = render(
      <PlanLimitsChip variant="full" pollInterval={5000} />,
    )
    expect(screen.queryByTestId('plan-limits-chip')).toBeNull()
    // Off, the overview is not polled at all
    expect(overviewReads).not.toHaveBeenCalled()
    unmount()
    writeSettingsPatch({ planLimitsMode: 'used' })
    overview.accounts = []
    render(<PlanLimitsChip variant="rail" pollInterval={5000} />)
    expect(screen.queryByTestId('plan-limits-chip')).toBeNull()
    // Shown, it reads the overview asking for the limits
    expect(overviewReads).toHaveBeenCalledWith(5000, true)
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

  it.each([
    // A phone: the header chip left of the middle, the panel 374 wide
    ['header', 390, { left: 110, right: 163, top: 40, bottom: 72 }, 374, '8px'],
    // A desktop header: hung from the chip's right edge
    [
      'header',
      1280,
      { left: 900, right: 1000, top: 8, bottom: 40 },
      384,
      '616px',
    ],
    // The sidebar's footer near the right edge of a narrow window
    ['full', 400, { left: 200, right: 260, top: 500, bottom: 540 }, 384, '8px'],
  ] as const)(
    'keeps the %s popover inside a %ipx window',
    async (variant, vw, rect, width, left) => {
      const innerWidth = window.innerWidth
      Object.defineProperty(window, 'innerWidth', {
        configurable: true,
        value: vw,
      })
      const offsetWidth = vi
        .spyOn(HTMLElement.prototype, 'offsetWidth', 'get')
        .mockReturnValue(width)
      try {
        render(<PlanLimitsChip variant={variant} pollInterval={5000} />)
        vi.spyOn(chip(), 'getBoundingClientRect').mockReturnValue({
          ...rect,
          x: rect.left,
          y: rect.top,
          width: rect.right - rect.left,
          height: rect.bottom - rect.top,
          toJSON: () => ({}),
        })
        await act(async () => fireEvent.click(chip()))
        const pop = screen.getByRole('dialog', { name: 'Plan limits' })
        expect(pop.style.left).toBe(left)
        expect(pop.style.right).toBe('')
      } finally {
        offsetWidth.mockRestore()
        Object.defineProperty(window, 'innerWidth', {
          configurable: true,
          value: innerWidth,
        })
      }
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

  it('dims a stale account and leaves out an agent without one', async () => {
    overview.accounts = [{ ...CLAUDE, updatedAt: at(-3_600_000) }]
    for (const variant of ['full', 'header'] as const) {
      const { unmount } = render(
        <PlanLimitsChip variant={variant} pollInterval={5000} />,
      )
      expect(chip()).toHaveAccessibleName(
        'Plan limits: Claude Code Weekly 92% used',
      )
      // A stale number colours nothing
      expect(chip()).toHaveAttribute('data-level', 'normal')
      expect(chip().querySelector('.opacity-60')).not.toBeNull()
      unmount()
    }
  })

  it('says when no window is running', () => {
    overview.accounts = [{ ...CODEX, windows: [] }]
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    expect(chip()).toHaveAccessibleName('Plan limits: no numbers yet')
    expect(chip()).toHaveTextContent('—')
  })

  it('closes on a tap outside, not inside, nor while a confirm is open', async () => {
    mockFetch.mockResolvedValue(
      STATUS({
        pendingDirs: [
          { key: 'p1', agent: 'claude', name: '/home/u/work-claude' },
        ],
      }),
    )
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const pop = screen.getByRole('dialog', { name: 'Plan limits' })
    fireEvent.pointerDown(pop)
    expect(popover()).not.toBeNull()
    const row = await screen.findByTestId('plan-limits-pending')
    await act(async () =>
      fireEvent.click(within(row).getByRole('button', { name: 'Confirm' })),
    )
    fireEvent.pointerDown(document.body)
    expect(popover()).not.toBeNull()
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' })),
    )
    expect(mockConsent).not.toHaveBeenCalled()
    fireEvent.pointerDown(document.body)
    expect(popover()).toBeNull()
    // The chip toggles it too, a tap's pointerdown on it closing nothing
    await act(async () => fireEvent.click(chip()))
    await act(async () => {
      fireEvent.pointerDown(chip())
      fireEvent.click(chip())
    })
    expect(popover()).toBeNull()
  })

  it('wraps Tab and Shift+Tab around the popover', async () => {
    mockFetch.mockResolvedValue(
      STATUS({
        pendingDirs: [
          { key: 'p1', agent: 'claude', name: '/home/u/work-claude' },
        ],
      }),
    )
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const pop = screen.getByRole('dialog', { name: 'Plan limits' })
    const confirm = await within(pop).findByRole('button', { name: 'Confirm' })
    const refresh = within(pop).getByRole('button', { name: 'Refresh' })
    confirm.focus()
    fireEvent.keyDown(pop, { key: 'Tab' })
    expect(refresh).toHaveFocus()
    fireEvent.keyDown(pop, { key: 'Tab', shiftKey: true })
    expect(confirm).toHaveFocus()
    // A key it does not handle changes nothing
    fireEvent.keyDown(pop, { key: 'a' })
    expect(confirm).toHaveFocus()
    // Inside, Tab and Shift+Tab are the browser's
    fireEvent.keyDown(pop, { key: 'Tab', shiftKey: true })
    expect(confirm).toHaveFocus()
    refresh.focus()
    fireEvent.keyDown(pop, { key: 'Tab' })
    expect(refresh).toHaveFocus()
    // From the panel itself, Shift+Tab goes to the last
    pop.focus()
    fireEvent.keyDown(pop, { key: 'Tab', shiftKey: true })
    expect(confirm).toHaveFocus()
  })

  it('says why a refresh or a confirm failed, and nothing when the status cannot be read', async () => {
    mockRefresh.mockRejectedValue(new PlanLimitsError('plan_limits_off'))
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const pop = screen.getByRole('dialog', { name: 'Plan limits' })
    await act(async () =>
      fireEvent.click(within(pop).getByRole('button', { name: 'Refresh' })),
    )
    expect(within(pop).getByRole('alert')).toHaveTextContent(
      'Reading the sign-ins for plan limits is off',
    )
    cleanup()
    mockFetch.mockResolvedValue(
      STATUS({
        pendingDirs: [
          { key: 'p1', agent: 'claude', name: '/home/u/work-claude' },
        ],
      }),
    )
    mockConsent.mockRejectedValue(new Error('network'))
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    const row = await screen.findByTestId('plan-limits-pending')
    await act(async () =>
      fireEvent.click(within(row).getByRole('button', { name: 'Confirm' })),
    )
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Read this directory' }),
      ),
    )
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Plan limits could not be changed',
    )
    cleanup()
    mockFetch.mockRejectedValue(new Error('down'))
    render(<PlanLimitsChip variant="full" pollInterval={5000} />)
    await act(async () => fireEvent.click(chip()))
    expect(screen.queryByTestId('plan-limits-pending')).toBeNull()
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
