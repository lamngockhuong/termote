import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PlanLimitsStatus } from '../hooks/use-mux-api'

const { mockFetch, mockConsent, mockStatusline } = vi.hoisted(() => ({
  mockFetch: vi.fn(),
  mockConsent: vi.fn(),
  mockStatusline: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPlanLimits: () => mockFetch(),
  setPlanLimitsConsent: (...a: unknown[]) => mockConsent(...a),
  setPlanLimitsStatusline: (...a: unknown[]) => mockStatusline(...a),
}))

import { PlanLimitsError } from '../hooks/use-mux-api'
import { loadLocale } from '../i18n/catalogs'
import { renderWithLocale } from '../i18n/test-utils'
import { PlanLimitsSection } from './plan-limits-section'

const status = (over: Partial<PlanLimitsStatus> = {}): PlanLimitsStatus => ({
  os: 'darwin',
  full: true,
  consent: {
    available: true,
    enabled: false,
    pendingDirs: [],
    dirs: [
      { key: 'c', agent: 'claude', name: '/Users/u/.claude' },
      { key: 'x', agent: 'codex', name: '/Users/u/.codex' },
    ],
  },
  places: [
    {
      agent: 'claude',
      where: 'Keychain: Claude Code-credentials',
      fields: 'claudeAiOauth.accessToken',
    },
    {
      agent: 'codex',
      where: '/Users/u/.codex/auth.json',
      fields: 'tokens.access_token',
    },
  ],
  statusline: { available: true, installed: [] },
  ...over,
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
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const readSwitch = () =>
  screen.getByRole('switch', { name: 'Read the sign-ins for plan limits' })
const statuslineSwitch = () =>
  screen.getByRole('switch', {
    name: "Read Claude's limits from its status line",
  })

// Waits for the section to load, then flips the switch
async function clickSwitch(name: string) {
  const sw = await screen.findByRole('switch', { name })
  await act(async () => fireEvent.click(sw))
}

describe('PlanLimitsSection', () => {
  it.each([
    ['en', 'Codex: /h/auth.json (tokens.access_token)'],
    ['zh-CN', 'Codex：/h/auth.json（tokens.access_token）'],
  ] as const)(
    'joins an agent, a file and its fields in %s',
    async (locale, line) => {
      await loadLocale('zh-CN')
      mockFetch.mockResolvedValue(
        status({
          places: [
            {
              agent: 'codex',
              where: '/h/auth.json',
              fields: 'tokens.access_token',
            },
          ],
        }),
      )
      renderWithLocale(<PlanLimitsSection />, locale)
      const [read] = await screen.findAllByRole('switch')
      await act(async () => fireEvent.click(read))
      const [place] = within(
        screen.getByTestId('plan-limits-consent'),
      ).getAllByRole('listitem')
      expect(place.textContent).toBe(line)
    },
  )

  it('asks before reading the sign-ins, naming every place and the risks', async () => {
    mockFetch.mockResolvedValue(status())
    mockConsent.mockResolvedValue(
      status({ consent: { ...status().consent, enabled: true } }),
    )
    render(<PlanLimitsSection />)
    await clickSwitch('Read the sign-ins for plan limits')
    const dialog = screen.getByTestId('plan-limits-consent')
    expect(dialog).toHaveTextContent('machine that runs the server (macOS)')
    expect(dialog).toHaveTextContent('Keychain: Claude Code-credentials')
    expect(dialog).toHaveTextContent('/Users/u/.codex/auth.json')
    expect(dialog).toHaveTextContent('api.anthropic.com, chatgpt.com')
    expect(dialog).toHaveTextContent('Always Allow')
    expect(dialog).toHaveTextContent('confirm it on its own')
    expect(mockConsent).not.toHaveBeenCalled()
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Read the sign-ins' }),
      ),
    )
    expect(mockConsent).toHaveBeenCalledWith(true)
    expect(readSwitch()).toBeChecked()
  })

  it('turns reading off at once', async () => {
    mockFetch.mockResolvedValue(
      status({ consent: { ...status().consent, enabled: true } }),
    )
    mockConsent.mockResolvedValue(status())
    render(<PlanLimitsSection />)
    await clickSwitch('Read the sign-ins for plan limits')
    expect(mockConsent).toHaveBeenCalledWith(false)
  })

  it('leaves a view-only device the switches as they are', async () => {
    mockFetch.mockResolvedValue(status({ full: false, places: undefined }))
    render(<PlanLimitsSection />)
    expect(
      await screen.findByRole('switch', {
        name: 'Read the sign-ins for plan limits',
      }),
    ).toBeDisabled()
    expect(statuslineSwitch()).toBeDisabled()
    // Why it is held shows, not as a hint
    expect(screen.getByText(/Only a device with full access/)).not.toHaveClass(
      'sr-only',
    )
  })

  it("keeps each switch's hint out of sight, describing the switch", async () => {
    mockFetch.mockResolvedValue(status())
    render(<PlanLimitsSection />)
    const sw = await screen.findByRole('switch', {
      name: 'Read the sign-ins for plan limits',
    })
    const hint = document.getElementById(sw.getAttribute('aria-describedby')!)
    expect(hint).toHaveClass('sr-only')
    expect(sw).toHaveAccessibleDescription(hint!.textContent!)
    expect(
      document.getElementById(
        statuslineSwitch().getAttribute('aria-describedby')!,
      ),
    ).toHaveClass('sr-only')
  })

  it('asks before changing settings.json, and says where it left a changed status line', async () => {
    mockFetch.mockResolvedValue(status())
    mockStatusline.mockResolvedValue([
      { key: 'c', name: '/Users/u/.claude', outcome: 'installed' },
    ])
    render(<PlanLimitsSection />)
    await clickSwitch("Read Claude's limits from its status line")
    expect(screen.getByRole('dialog')).toHaveTextContent('/Users/u/.claude')
    expect(screen.getByRole('dialog')).toHaveTextContent(
      'settings.json.termote-bak',
    )
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Change settings.json' }),
      ),
    )
    expect(mockStatusline).toHaveBeenCalledWith(true)

    mockFetch.mockResolvedValue(
      status({
        statusline: {
          available: true,
          installed: [{ key: 'c', agent: 'claude' }],
        },
      }),
    )
    mockStatusline.mockResolvedValue([
      { key: 'c', name: '/Users/u/.claude', outcome: 'changed' },
    ])
    cleanup()
    render(<PlanLimitsSection />)
    await clickSwitch("Read Claude's limits from its status line")
    expect(mockStatusline).toHaveBeenLastCalledWith(false)
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Not put back in /Users/u/.claude',
    )
  })

  it('names an unknown OS as the server does, and the last status line report', async () => {
    mockFetch.mockResolvedValue(
      status({
        os: 'freebsd',
        statusline: {
          available: true,
          installed: [{ key: 'c', agent: 'claude' }],
          lastAt: new Date(Date.now() - 120_000).toISOString(),
        },
      }),
    )
    render(<PlanLimitsSection />)
    expect(await screen.findByText(/Last report 2 min ago/)).not.toHaveClass(
      'sr-only',
    )
    await clickSwitch('Read the sign-ins for plan limits')
    expect(screen.getByTestId('plan-limits-consent')).toHaveTextContent(
      '(freebsd)',
    )
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' })),
    )
    expect(mockConsent).not.toHaveBeenCalled()
  })

  it('cancels the status line, and names a dir the server did not', async () => {
    mockFetch.mockResolvedValue(status())
    render(<PlanLimitsSection />)
    await clickSwitch("Read Claude's limits from its status line")
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' })),
    )
    expect(mockStatusline).not.toHaveBeenCalled()
    cleanup()
    mockFetch.mockResolvedValue(
      status({
        statusline: {
          available: true,
          installed: [{ key: 'c', agent: 'claude' }],
        },
      }),
    )
    mockStatusline.mockResolvedValue([{ key: 'c', outcome: 'changed' }])
    render(<PlanLimitsSection />)
    await clickSwitch("Read Claude's limits from its status line")
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Not put back in :',
    )
  })

  it('shows a failed consent, and nothing when the state cannot be read', async () => {
    mockFetch.mockResolvedValue(status())
    mockConsent.mockRejectedValue(new PlanLimitsError('plan_limits_off'))
    render(<PlanLimitsSection />)
    await clickSwitch('Read the sign-ins for plan limits')
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Read the sign-ins' }),
      ),
    )
    expect(await screen.findByRole('alert')).toHaveTextContent('is off')
    cleanup()
    mockFetch.mockRejectedValue(new Error('down'))
    const { container } = render(<PlanLimitsSection />)
    await act(async () => {})
    expect(container).toBeEmptyDOMElement()
  })

  it('locks the status line with its reason, and shows a refusal by its code', async () => {
    mockFetch.mockResolvedValue(
      status({
        statusline: { available: false, reason: 'native_only', installed: [] },
      }),
    )
    render(<PlanLimitsSection />)
    expect(
      await screen.findByRole('switch', {
        name: "Read Claude's limits from its status line",
      }),
    ).toBeDisabled()
    expect(screen.getByText(/not the container/)).not.toHaveClass('sr-only')
    expect(statuslineSwitch()).not.toHaveAttribute('aria-describedby')
    cleanup()
    mockFetch.mockResolvedValue(status())
    mockStatusline.mockRejectedValue(
      new PlanLimitsError('plan_limits_statusline_managed'),
    )
    render(<PlanLimitsSection />)
    await clickSwitch("Read Claude's limits from its status line")
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Change settings.json' }),
      ),
    )
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "An administrator's policy",
    )
  })

  it('names the machine open, whose sign-ins and settings.json it changes', async () => {
    mockFetch.mockResolvedValue(status())
    mockConsent.mockResolvedValue(status())
    render(<PlanLimitsSection machine={'pi\u202e'} />)
    expect(await screen.findByTestId('plan-limits-machine')).toHaveTextContent(
      'The plan limits of pi⟨U+202E⟩, the machine open now',
    )
    await clickSwitch('Read the sign-ins for plan limits')
    const dialog = screen.getByTestId('plan-limits-consent')
    expect(dialog).toHaveTextContent(
      'on pi⟨U+202E⟩ (macOS), the machine open now',
    )
    expect(dialog).not.toHaveTextContent('machine that runs the server')
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' })),
    )
    await clickSwitch("Read Claude's limits from its status line")
    expect(
      screen.getByText(
        /changes the files on pi⟨U\+202E⟩, the machine open now/,
      ),
    ).toBeInTheDocument()
  })

  it('tells a server without sign-in that a signed-in browser turns them on', async () => {
    mockFetch.mockResolvedValue(status({ full: false, browserOnly: true }))
    render(<PlanLimitsSection />)
    expect(
      await screen.findByText(/this server runs without sign-in/),
    ).toBeInTheDocument()
    expect(readSwitch()).toBeDisabled()
    expect(statuslineSwitch()).toBeDisabled()
  })

  it('lets a server without sign-in turn them off', async () => {
    const on = status({ full: false, browserOnly: true })
    on.consent.enabled = true
    on.statusline.installed = [{ key: 'claude-dir:x', agent: 'claude' }]
    mockFetch.mockResolvedValue(on)
    mockConsent.mockResolvedValue(on)
    render(<PlanLimitsSection />)
    expect(
      await screen.findByText(/can only be turned off here/),
    ).toBeInTheDocument()
    expect(readSwitch()).toBeEnabled()
    expect(statuslineSwitch()).toBeEnabled()
    await clickSwitch('Read the sign-ins for plan limits')
    expect(mockConsent).toHaveBeenCalledWith(false)
  })

  it('tells another machine reached from a server without sign-in that it only turns them off', async () => {
    mockFetch.mockResolvedValue(status({ full: false, browserOnly: true }))
    render(<PlanLimitsSection machine="pi" />)
    expect(
      await screen.findByText(/here it can only be turned off/),
    ).toBeInTheDocument()
  })

  it('tells a client that may not change them on another machine who may', async () => {
    mockFetch.mockResolvedValue(status({ full: false, places: undefined }))
    render(<PlanLimitsSection machine="pi" />)
    expect(
      await screen.findByText(
        /On another machine, only a browser signed in with the password/,
      ),
    ).toBeInTheDocument()
    expect(readSwitch()).toBeDisabled()
  })

  it('shows a refusal of another Termote by its code', async () => {
    mockFetch.mockResolvedValue(status())
    mockConsent.mockRejectedValue(
      new PlanLimitsError('plan_limits_browser_only'),
    )
    render(<PlanLimitsSection machine="pi" />)
    await clickSwitch('Read the sign-ins for plan limits')
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Read the sign-ins' }),
      ),
    )
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Plan limits are turned on only from a browser signed in',
    )
  })

  it('says nothing of a machine on this server', async () => {
    mockFetch.mockResolvedValue(status())
    render(<PlanLimitsSection machine="" />)
    await screen.findByRole('switch', {
      name: 'Read the sign-ins for plan limits',
    })
    expect(screen.queryByTestId('plan-limits-machine')).toBeNull()
  })
})
