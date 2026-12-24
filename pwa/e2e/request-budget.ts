// How often each screen may ask the server for each API: the one place of the
// limits request-budget.spec.ts checks. When one may be raised:
// docs/performance-measurement.md.
import { apiName } from '../../scripts/perf/api-name.mjs'

// How long the requests are counted, in seconds
export const WINDOW = 30

// What an API is expected to be asked: once every period seconds, times
// over. Written here as numbers, never read from the PWA's constants: a
// shorter period there has to fail the test, not move its limit.
interface Poll {
  period: number
  times?: number
}

const expected = ({ period, times = 1 }: Poll) => (WINDOW / period) * times

// A fifth more than expected, and one: a read at each edge of the window
export const limitOf = (poll: Poll) => Math.ceil(expected(poll) * 1.2) + 1

// An API a screen's budget does not name may be asked this often: a read made
// once is fine, a new poll is not
const UNLISTED = 1

const every = (period: number): Poll => ({ period })

// Read on every screen
const COMMON = {
  snapshot: every(5),
  'overview?pane=': every(5),
  system: every(10),
  // 5 s once a machine is added; the test's server has none
  machines: every(30),
}
// Read on the screens other than the overview, which has its own reads
const PANE = {
  ...COMMON,
  'overview?only=accounts': every(5),
  asks: every(5),
  'jobs?all=1': every(15),
}

export const BUDGET = {
  Terminal: PANE,
  Chat: {
    ...PANE,
    // While the agent works; every 4 s while it rests
    'panes/{id}/agent/prompt': every(1),
    'panes/{id}/agent/transcript': every(1.5),
    'panes/{id}/agent/subagents': every(3),
  },
  Changes: {
    ...PANE,
    'panes/{id}/files/changes': every(5),
  },
  Overview: {
    ...COMMON,
    overview: every(5),
    activity: every(5),
    'jobs?all=1': every(5),
    // Twice: the overview's poll reads the asks, and so does the poll of the
    // asks alone, which skips its turn only when the last read is less than
    // 4.75 s old (pwa/src/hooks/use-jobs.ts, pollAsks). Which of the two
    // happens depends on how the two timers fall: 6 to 12 reads in 30 s.
    asks: { period: 5, times: 2 },
    schedules: every(15),
    'pr-triggers': every(15),
  },
} satisfies Record<string, Record<string, Poll>>

export type Screen = keyof typeof BUDGET

export interface ApiRequest {
  url: string
  method: string
}

export interface BudgetResult {
  // One line per API: its count, its limit and what is wrong with it
  table: string
  // The APIs over their limit, or not asked at all
  problems: string[]
}

// Counts the requests a screen made in WINDOW seconds against its budget.
export function checkBudget(screen: Screen, requests: ApiRequest[]): BudgetResult {
  const budget: Record<string, Poll> = BUDGET[screen]
  const counts = new Map<string, number>(Object.keys(budget).map((name) => [name, 0]))
  for (const { url, method } of requests) {
    const name = apiName(url, method)
    if (name !== undefined) counts.set(name, (counts.get(name) ?? 0) + 1)
  }
  const perMinute = (n: number) => String(Math.round((n * 60) / WINDOW))
  const problems: string[] = []
  const rows = [...counts]
    .sort((a, b) => b[1] - a[1])
    .map(([name, count]) => {
      const poll = budget[name]
      const limit = poll ? limitOf(poll) : UNLISTED
      let problem = ''
      if (count > limit) problem = poll ? 'OVER' : 'OVER, not in the budget'
      // A screen that asked for nothing was not measured. A poll as long as
      // the window may fall just outside it.
      else if (count === 0 && poll.period < WINDOW) problem = 'NEVER ASKED'
      if (problem) problems.push(`${name}: ${count} in ${WINDOW} s, limit ${limit} (${problem})`)
      return [name, String(count), String(limit), perMinute(count), perMinute(limit), problem]
    })
  const total = [...counts.values()].reduce((a, n) => a + n, 0)
  const lines = [
    ['API', `in ${WINDOW} s`, 'limit', 'a minute', 'limit a minute', ''],
    ...rows,
    ['Total', String(total), '', perMinute(total), '', ''],
  ]
  const widths = lines[0].map((_, i) => Math.max(...lines.map((l) => l[i].length)))
  const table = lines
    .map((l) => l.map((c, i) => (i === 0 || i === 5 ? c.padEnd(widths[i]) : c.padStart(widths[i]))).join('  ').trimEnd())
    .join('\n')
  return { table: `${screen}\n${table}`, problems }
}
