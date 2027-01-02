import { describe, expect, it } from 'vitest'
import { type OverviewAccount, PlanLimitsError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  accountStale,
  pickWindow,
  planLimitsDocsUrl,
  planLimitsErrorText,
  resetIn,
  resolvePlanLimitsMode,
  resolvePlanLimitsWindow,
  shownPercent,
  windowKind,
  windowName,
} from './plan-limits'

const t = tFor('en')
const NOW = Date.parse('2026-11-29T08:00:00Z')
const at = (ms: number) => new Date(NOW + ms).toISOString()

const CLAUDE: OverviewAccount = {
  key: 'c',
  agent: 'claude',
  updatedAt: at(-60_000),
  windows: [
    {
      usedPercent: 17,
      windowMinutes: 300,
      kind: 'session',
      resetsAt: at(3_600_000),
    },
    { usedPercent: 42, windowMinutes: 10080, kind: 'weekly' },
    { usedPercent: 63, windowMinutes: 10080, kind: 'weekly', model: 'Fable' },
  ],
}

describe('plan limits', () => {
  it('keeps only known settings', () => {
    expect(resolvePlanLimitsMode('remaining')).toBe('remaining')
    expect(resolvePlanLimitsMode('percent')).toBe('used')
    expect(resolvePlanLimitsWindow('session')).toBe('session')
    expect(resolvePlanLimitsWindow(3)).toBe('weekly')
  })

  it('shows the share used or left', () => {
    expect(shownPercent(17, 'used')).toBe(17)
    expect(shownPercent(17, 'remaining')).toBe(83)
    expect(shownPercent(140, 'remaining')).toBe(0)
  })

  it('names a window by its kind, its model or its label', () => {
    expect(windowName(CLAUDE.windows[0], t)).toBe('Session')
    expect(windowName(CLAUDE.windows[2], t)).toBe('Weekly · Fable')
    expect(
      windowName({ usedPercent: 1, windowMinutes: 300, label: 'Spark' }, t),
    ).toBe('Spark · 5h')
    expect(
      windowName(
        { usedPercent: 1, windowMinutes: 10080, model: 'Op\u202eus' },
        t,
      ),
    ).toBe('Weekly · Op⟨U+202E⟩us')
    expect(windowKind({ usedPercent: 1, windowMinutes: 43200 })).toBe('monthly')
    expect(windowKind({ usedPercent: 1, windowMinutes: 300 })).toBe('session')
  })

  it("picks the chip's window", () => {
    expect(pickWindow(CLAUDE, 'weekly', NOW)?.usedPercent).toBe(42)
    expect(pickWindow(CLAUDE, 'session', NOW)?.usedPercent).toBe(17)
    // The session window has reset: none to show
    expect(pickWindow(CLAUDE, 'session', NOW + 2 * 3_600_000)).toBeUndefined()
    const free: OverviewAccount = {
      key: 'x',
      agent: 'codex',
      windows: [{ usedPercent: 60, windowMinutes: 43200 }],
    }
    expect(pickWindow(free, 'weekly', NOW)?.usedPercent).toBe(60)
  })

  it('takes the fullest of several windows of a kind', () => {
    const two: OverviewAccount = {
      key: 'y',
      agent: 'claude',
      windows: [
        { usedPercent: 70, windowMinutes: 300, kind: 'session' },
        { usedPercent: 20, windowMinutes: 300, kind: 'session' },
      ],
    }
    expect(pickWindow(two, 'session', NOW)?.usedPercent).toBe(70)
  })

  it('links the docs in the page language', () => {
    expect(planLimitsDocsUrl('vi')).toBe(
      'https://termote.ohnice.app/vi/usage/overview/#plan-limits',
    )
    expect(planLimitsDocsUrl('en')).toBe(
      'https://termote.ohnice.app/usage/overview/#plan-limits',
    )
  })

  it('tells a refusal by its code, and nothing for a refresh too soon', () => {
    expect(planLimitsErrorText(new PlanLimitsError('plan_limits_off'), t)).toBe(
      'Reading the sign-ins for plan limits is off',
    )
    expect(
      planLimitsErrorText(new PlanLimitsError('plan_limits_throttled'), t),
    ).toBeNull()
    expect(planLimitsErrorText(new Error('network'), t)).toBe(
      'Plan limits could not be changed',
    )
  })

  it('counts down to a reset', () => {
    expect(resetIn(at(3 * 3_600_000 + 12 * 60_000), NOW, t)).toBe(
      'resets in 3h 12m',
    )
    expect(resetIn(at(2 * 86_400_000 + 4 * 3_600_000), NOW, t)).toBe(
      'resets in 2d 4h',
    )
    expect(resetIn(at(5 * 60_000), NOW, t)).toBe('resets in 5m')
    expect(resetIn(at(-1), NOW, t)).toBeUndefined()
    expect(resetIn(undefined, NOW, t)).toBeUndefined()
  })

  it('tells stale numbers', () => {
    expect(accountStale(CLAUDE, NOW)).toBe(false)
    expect(accountStale({ ...CLAUDE, updatedAt: at(-31 * 60_000) }, NOW)).toBe(
      true,
    )
    expect(accountStale({ ...CLAUDE, updatedAt: undefined }, NOW)).toBe(true)
  })
})

// The pages the Settings link opens
const DOCS = import.meta.glob<string>(
  [
    '../../../website/src/content/docs/usage/overview.mdx',
    '../../../website/src/content/docs/vi/usage/overview.mdx',
  ],
  { query: '?raw', import: 'default', eager: true },
)

describe('the plan limits docs link', () => {
  it.each(['en', 'vi'] as const)('opens a section that exists in %s', (l) => {
    const url = new URL(planLimitsDocsUrl(l))
    expect(url.origin).toBe('https://termote.ohnice.app')
    const page =
      DOCS[
        `../../../website/src/content/docs${url.pathname.replace(/\/$/, '')}.mdx`
      ]
    expect(page).toContain(`<a id="${url.hash.slice(1)}"></a>`)
    expect(page).toContain('.credentials.json')
    expect(page).toContain('auth.json')
  })
})
