import { render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { OverviewAccount } from '../hooks/use-mux-api'
import { writeSettingsPatch } from '../hooks/use-settings'
import { AccountUsageStrip } from './account-usage-strip'

const NOW = new Date(2026, 9, 14, 9, 0).getTime()
const account = (over: Partial<OverviewAccount> = {}): OverviewAccount => ({
  key: 'k1',
  agent: 'codex',
  plan: 'plus',
  windows: [
    {
      usedPercent: 42,
      windowMinutes: 300,
      resetsAt: new Date(2026, 9, 14, 14, 30).toISOString(),
    },
    { usedPercent: 95, windowMinutes: 10080 },
  ],
  updatedAt: new Date(NOW - 3 * 60_000).toISOString(),
  ...over,
})

afterEach(() => writeSettingsPatch({ planLimitsMode: 'used' }))

describe('AccountUsageStrip', () => {
  it('shows the share left in remaining mode, and nothing when off', () => {
    writeSettingsPatch({ planLimitsMode: 'remaining' })
    const { unmount } = render(
      <AccountUsageStrip accounts={[account()]} now={NOW} />,
    )
    const strip = screen.getByRole('region', { name: 'Accounts' })
    expect(strip).toHaveTextContent('Session58% left')
    const weekly = within(strip).getByRole('meter', {
      name: 'Codex Weekly limit',
    })
    expect(weekly).toHaveAttribute('aria-valuetext', '5% left')
    expect(weekly).toHaveAttribute('data-level', 'danger')
    expect(
      within(strip).getByRole('meter', { name: 'Codex Session limit' }),
    ).toHaveAttribute('aria-valuetext', '58% left, resets 14:30')
    unmount()
    writeSettingsPatch({ planLimitsMode: 'off' })
    const { container } = render(
      <AccountUsageStrip accounts={[account()]} now={NOW} />,
    )
    expect(container).toBeEmptyDOMElement()
  })

  it('says where numbers of no known time come from, in the popover only', () => {
    const a = account({
      updatedAt: undefined,
      source: 'api',
      email: 'a@example.test',
    })
    const { unmount } = render(
      <AccountUsageStrip accounts={[a]} now={NOW} layout="stack" />,
    )
    const strip = screen.getByRole('region', { name: 'Accounts' })
    expect(strip).toHaveTextContent('from the usage API')
    expect(strip).toHaveTextContent('a@example.test')
    expect(strip).not.toHaveTextContent('updated')
    unmount()
    render(<AccountUsageStrip accounts={[a]} now={NOW} />)
    expect(
      screen.getByRole('region', { name: 'Accounts' }),
    ).not.toHaveTextContent('from the usage API')
  })

  it('shows nothing without an account', () => {
    const { container } = render(<AccountUsageStrip accounts={[]} now={NOW} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows the hidden characters of a plan', () => {
    render(
      <AccountUsageStrip
        accounts={[account({ plan: 'pro\u202e' })]}
        now={NOW}
      />,
    )
    expect(screen.getByRole('region', { name: 'Accounts' })).toHaveTextContent(
      'Codex · pro⟨U+202E⟩',
    )
  })

  it('shows each window, its reset and how old the numbers are', () => {
    render(<AccountUsageStrip accounts={[account()]} now={NOW} />)
    const strip = screen.getByRole('region', { name: 'Accounts' })
    expect(strip).toHaveTextContent('Codex · plus')
    expect(strip).toHaveTextContent('Session42%resets 14:30')
    expect(strip).toHaveTextContent('Weekly95%')
    expect(strip).toHaveTextContent('updated 3 min ago')
    const five = within(strip).getByRole('meter', {
      name: 'Codex Session limit',
    })
    expect(five).toHaveAttribute('aria-valuetext', '42% used, resets 14:30')
    const seven = within(strip).getByRole('meter', {
      name: 'Codex Weekly limit',
    })
    expect(seven).toHaveAttribute('aria-valuetext', '95% used')
    expect(seven).toHaveAttribute('data-level', 'danger')
    expect(strip.firstElementChild).not.toHaveAttribute('data-stale')
  })

  it('leaves out a window past its reset', () => {
    render(
      <AccountUsageStrip
        accounts={[
          account({
            windows: [
              {
                usedPercent: 80,
                windowMinutes: 300,
                resetsAt: new Date(NOW - 60_000).toISOString(),
              },
              { usedPercent: 10, windowMinutes: 10080 },
            ],
          }),
        ]}
        now={NOW}
      />,
    )
    const strip = screen.getByRole('region', { name: 'Accounts' })
    expect(
      within(strip).queryByRole('meter', { name: 'Codex Session limit' }),
    ).toBeNull()
    expect(strip).toHaveTextContent('Weekly10%')
  })

  it('dims numbers older than half an hour, or of no readable time', () => {
    render(
      <AccountUsageStrip
        accounts={[
          account({
            key: 'old',
            plan: undefined,
            updatedAt: new Date(NOW - 31 * 60_000).toISOString(),
          }),
          account({ key: 'bad', updatedAt: 'yesterday' }),
        ]}
        now={NOW}
      />,
    )
    const [old, bad] = Array.from(
      screen.getByRole('region', { name: 'Accounts' }).children,
    )
    expect(old).toHaveAttribute('data-stale', 'true')
    expect(old).toHaveClass('opacity-60')
    expect(old).toHaveTextContent(/^CodexSession/)
    expect(old).toHaveTextContent('updated 31 min ago')
    expect(bad).toHaveAttribute('data-stale', 'true')
    expect(bad).not.toHaveTextContent('updated')
  })

  it('shows a loading row for an agent still being asked, none for one shown', () => {
    const { container, unmount } = render(
      <AccountUsageStrip
        accounts={[account()]}
        now={NOW}
        loading={['claude', 'codex']}
      />,
    )
    const rows = screen.getAllByRole('status', { name: 'Loading plan limits' })
    expect(rows).toHaveLength(1)
    expect(rows[0]).toHaveAttribute('data-agent', 'claude')
    expect(rows[0]).toHaveTextContent('Claude Code')
    unmount()
    // Nothing loading and no account: nothing at all
    const empty = render(<AccountUsageStrip accounts={[]} now={NOW} />)
    expect(empty.container).toBeEmptyDOMElement()
    expect(container).toBeEmptyDOMElement()
  })
})
