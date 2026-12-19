// The demo's cron, as server/cron_expr.go reads one: five fields (minute,
// hour, day of month, month, day of week), each `*`, a number, a range
// `a-b`, a step `*/n`, `a-b/n` or `a/n`, or a list of those; months and days
// of week by their English three-letter names too, Sunday as 0 or 7; the
// @hourly, @daily (@midnight), @weekly, @monthly and @yearly (@annually)
// macros. When both days are restricted, a day matching either one is due;
// when either starts with `*`, a day must match both. Times are wall-clock
// times of the schedule's zone: one the clock skips runs at the jump, never
// before the time set, and one the clock passes twice runs once.

const MAX_EXPR = 200
// Feb 29 on a given day of the week comes around within 28 years
const SEARCH_DAYS = 366 * 29
const MINUTE = 60_000
const HOUR = 60 * MINUTE

const MACROS: Record<string, string> = {
  '@yearly': '0 0 1 1 *',
  '@annually': '0 0 1 1 *',
  '@monthly': '0 0 1 * *',
  '@weekly': '0 0 * * 0',
  '@daily': '0 0 * * *',
  '@midnight': '0 0 * * *',
  '@hourly': '0 * * * *',
}

interface Field {
  name: string
  min: number
  max: number
  // The field's names, the first one standing for min
  names?: readonly string[]
}

const FIELDS: readonly Field[] = [
  { name: 'minute', min: 0, max: 59 },
  { name: 'hour', min: 0, max: 23 },
  { name: 'day of month', min: 1, max: 31 },
  {
    name: 'month',
    min: 1,
    max: 12,
    names: [
      'jan',
      'feb',
      'mar',
      'apr',
      'may',
      'jun',
      'jul',
      'aug',
      'sep',
      'oct',
      'nov',
      'dec',
    ],
  },
  // 7 is Sunday too, folded to 0
  {
    name: 'day of week',
    min: 0,
    max: 7,
    names: ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'],
  },
]

export const FIVE_FIELDS =
  'a cron expression has 5 fields: minute hour day month weekday'

export interface Cron {
  minute: Set<number>
  hour: Set<number>
  day: Set<number>
  month: Set<number>
  weekday: Set<number>
  // The field starts with `*`: not restricted
  dayAny: boolean
  weekdayAny: boolean
}

function value(s: string, f: Field): number | null {
  const named = f.names?.indexOf(s.toLowerCase()) ?? -1
  if (named >= 0) return f.min + named
  if (!/^\d+$/.test(s)) return null
  const n = Number(s)
  return n < f.min || n > f.max ? null : n
}

// The values part allows, or what is wrong with it
function field(part: string, f: Field): Set<number> | string {
  const out = new Set<number>()
  const takes = `the ${f.name} field takes ${f.min} to ${f.max}: "${part}"`
  for (const item of part.split(',')) {
    const slash = item.indexOf('/')
    const rng = slash < 0 ? item : item.slice(0, slash)
    const stepText = slash < 0 ? undefined : item.slice(slash + 1)
    let step = 1
    if (stepText !== undefined) {
      const n = /^\d+$/.test(stepText) ? Number(stepText) : 0
      if (n < 1 || n > f.max)
        return `the ${f.name} field has a step that is not a number from 1 to ${f.max}: "${item}"`
      step = n
    }
    let lo = f.min
    let hi = f.max
    if (rng === '*') {
      // Day of week runs to Saturday: 7, Sunday again, adds no day
      if (f.max === 7) hi = 6
    } else if (rng.includes('-')) {
      const dash = rng.indexOf('-')
      const a = value(rng.slice(0, dash), f)
      const b = value(rng.slice(dash + 1), f)
      if (a === null || b === null) return takes
      if (a > b)
        return `the ${f.name} field has a range that runs backwards: "${item}"`
      lo = a
      hi = b
    } else {
      const v = value(rng, f)
      if (v === null) return takes
      lo = v
      hi = v
      if (stepText !== undefined) {
        hi = f.max
        if (f.max === 7) {
          // `1/2` stops at Saturday; `7/2` starts from Sunday as `0/2`
          hi = 6
          if (lo === 7) lo = 0
        }
      }
    }
    for (let v = lo; v <= hi; v += step) out.add(v)
  }
  return out
}

// The expression read, or why it is not one
export function parseCron(expr: string): Cron | string {
  let s = expr.trim()
  if (s.length > MAX_EXPR) return 'the cron expression is too long'
  s = MACROS[s.toLowerCase()] ?? s
  const parts = s.split(/\s+/).filter(Boolean)
  if (parts.length !== 5) return FIVE_FIELDS
  const sets: Set<number>[] = []
  for (const [i, part] of parts.entries()) {
    const set = field(part, FIELDS[i])
    if (typeof set === 'string') return set
    sets.push(set)
  }
  const [minute, hour, day, month, weekday] = sets
  if (weekday.delete(7)) weekday.add(0)
  return {
    minute,
    hour,
    day,
    month,
    weekday,
    dayAny: parts[2].startsWith('*'),
    weekdayAny: parts[4].startsWith('*'),
  }
}

// A reader of zone's wall clock, null when zone is not one
export function zoneFormat(zone: string): Intl.DateTimeFormat | null {
  if (!zone) return null
  try {
    return new Intl.DateTimeFormat('en-US', {
      timeZone: zone,
      hourCycle: 'h23',
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
    })
  } catch {
    return null
  }
}

interface Wall {
  y: number
  mo: number
  d: number
  h: number
  mi: number
}

// The wall clock fmt reads at instant ms
export function wallClock(fmt: Intl.DateTimeFormat, ms: number): Wall {
  const p: Record<string, number> = {}
  for (const part of fmt.formatToParts(ms)) p[part.type] = Number(part.value)
  return { y: p.year, mo: p.month, d: p.day, h: p.hour % 24, mi: p.minute }
}

const asUTC = (w: Wall) => Date.UTC(w.y, w.mo - 1, w.d, w.h, w.mi)

// The zone's offset at ms, to the minute
const offsetAt = (fmt: Intl.DateTimeFormat, ms: number) =>
  asUTC(wallClock(fmt, ms)) - Math.floor(ms / MINUTE) * MINUTE

// The instant of wall time w in fmt's zone. One the clock skips is the
// instant the clock jumps; one it passes twice, the first of them.
function instantOf(fmt: Intl.DateTimeFormat, w: Wall): number {
  const guess = asUTC(w)
  // The offsets on either side: a change of offset is months from another
  const before = offsetAt(fmt, guess - 12 * HOUR)
  const after = offsetAt(fmt, guess + 12 * HOUR)
  const early = guess - Math.max(before, after)
  const late = guess - Math.min(before, after)
  for (const t of [early, late])
    if (asUTC(wallClock(fmt, t)) === guess) return t
  // Skipped: the first minute of the offset after the jump
  let lo = early
  let hi = late
  while (hi - lo > MINUTE) {
    const mid = lo + Math.floor((hi - lo) / 2 / MINUTE) * MINUTE
    if (offsetAt(fmt, mid) === after) hi = mid
    else lo = mid
  }
  return hi
}

function dayDue(cron: Cron, y: number, mo: number, d: number): boolean {
  if (!cron.month.has(mo)) return false
  const day = cron.day.has(d)
  const weekday = cron.weekday.has(new Date(Date.UTC(y, mo - 1, d)).getUTCDay())
  return cron.dayAny || cron.weekdayAny ? day && weekday : day || weekday
}

// The first time after `after` (ms) cron is due in fmt's zone, undefined
// when none comes within SEARCH_DAYS (Feb 30), day by day as the server
// looks
export function nextRun(
  cron: Cron,
  fmt: Intl.DateTimeFormat,
  after: number,
): number | undefined {
  const w = wallClock(fmt, after)
  for (let i = 0; i < SEARCH_DAYS; i++) {
    const day = new Date(Date.UTC(w.y, w.mo - 1, w.d + i))
    const y = day.getUTCFullYear()
    const mo = day.getUTCMonth() + 1
    const d = day.getUTCDate()
    if (!dayDue(cron, y, mo, d)) continue
    // A daylight saving change moves a time by an hour at most: the
    // earliest is kept among those up to two hours past the first found
    let best: number | undefined
    let bestWall = -1
    for (let h = i === 0 ? Math.max(0, w.h - 2) : 0; h < 24; h++) {
      if (!cron.hour.has(h)) continue
      if (bestWall >= 0 && h * 60 > bestWall + 120) break
      for (let mi = 0; mi < 60; mi++) {
        if (!cron.minute.has(mi)) continue
        const t = instantOf(fmt, { y, mo, d, h, mi })
        if (t > after && (best === undefined || t < best)) {
          best = t
          if (bestWall < 0) bestWall = h * 60 + mi
        }
      }
    }
    if (best !== undefined) return best
  }
  return undefined
}

// The next count times cron is due after from (ms), as RFC 3339 instants
export function nextRuns(
  cron: Cron,
  fmt: Intl.DateTimeFormat,
  from: number,
  count: number,
): string[] {
  const out: string[] = []
  for (let t = from; out.length < count; ) {
    const n = nextRun(cron, fmt, t)
    if (n === undefined) break
    out.push(new Date(n).toISOString())
    t = n
  }
  return out
}
