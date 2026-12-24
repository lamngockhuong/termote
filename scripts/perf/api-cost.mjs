// What each API cost the page during the idle window: how often it was asked,
// the bytes its answers carried and how long they took. Read from the page's
// resource timing entries, so nothing is added to what is measured, and named
// by api-name.mjs, so no workspace, path or id is ever kept.
import { apiName } from './api-name.mjs'

// Evaluated in the page: sums the bytes fetch() and the page's own loads
// received from the resource timing entries, which are then cleared (the
// buffer is finite). With an end (ms since the epoch), the responses completed
// after it are left out: the idle window's count stops at its end.
//
// The entries of the API's requests are handed over one by one as [url, bytes,
// ms, end]. They are numbered, and the page keeps one only until a later call
// says it was received (seen): an answer that got lost loses none, and the
// page's heap, which is measured, never holds more than one interval of them.
export const fetchCounter = (seen, until = Infinity) => `((seen, until) => {
  const p = (window.__termotePerf ??= { bytes: 0, requests: 0, first: 0, apis: [] })
  p.apis.splice(0, seen - p.first)
  p.first = Math.max(p.first, seen)
  for (const e of performance.getEntriesByType('resource')) {
    const end = performance.timeOrigin + e.responseEnd
    if (end > until) continue
    const bytes = e.decodedBodySize || e.encodedBodySize || 0
    p.bytes += bytes
    p.requests++
    if (new URL(e.name).pathname.startsWith('/api/')) p.apis.push([e.name, bytes, e.duration, end])
  }
  performance.clearResourceTimings()
  return p
})(${seen}, ${until})`

// Keeps what the page hands over: { name, bytes, ms, end } per request
export class ApiLog {
  entries = []
  // How many entries were received, which the next fetchCounter tells the page
  seen = 0
  add({ first, apis }) {
    for (const [url, bytes, ms, end] of apis.slice(this.seen - first)) this.entries.push({ name: apiName(url), bytes, ms, end })
    this.seen = first + apis.length
  }
}

// The nearest-rank percentile of sorted numbers: one of them, never a value
// between two
export function percentile(sorted, p) {
  return sorted[Math.max(0, Math.ceil((p / 100) * sorted.length) - 1)]
}

const round = (v, d = 1) => Math.round(v * 10 ** d) / 10 ** d

// Per API, the requests that ended after from and up to to (ms since the
// epoch, the page's clock), the most asked first
export function summarizeApis(entries, from, to) {
  const minutes = (to - from) / 60_000
  const byName = new Map()
  for (const e of entries) {
    if (e.end <= from || e.end > to) continue
    if (!byName.has(e.name)) byName.set(e.name, [])
    byName.get(e.name).push(e)
  }
  const rows = [...byName].sort(([a, x], [b, y]) => y.length - x.length || (a < b ? -1 : 1))
  return Object.fromEntries(
    rows.map(([name, list]) => {
      const ms = list.map((e) => e.ms).sort((a, b) => a - b)
      return [
        name,
        {
          requests: list.length,
          perMin: round(list.length / minutes),
          kbPerMin: round(list.reduce((a, e) => a + e.bytes, 0) / 1024 / minutes),
          medianMs: round(percentile(ms, 50)),
          p95Ms: round(percentile(ms, 95)),
        },
      ]
    }),
  )
}
