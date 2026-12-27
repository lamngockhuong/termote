// The records of docs/records/perf/results.jsonl: reading them (the old ones
// too, which hold fewer numbers), finding the run a new one compares with, and
// the tables both are printed in.

// A line that does not parse may hold whole
// records an append without its newline joined, or end with one an append
// cut short: the whole ones are kept. Only the last line may be cut short;
// a damaged line before it is an error. rewrite says the file needs writing
// again (records split apart, a cut tail dropped, or no final newline)
function recoverLine(l) {
  const parts = []
  let pos = 0
  while (pos < l.length) {
    let end = -1
    for (let i = l.indexOf('}', pos); i >= 0; i = l.indexOf('}', i + 1)) {
      if (i + 1 < l.length && l[i + 1] !== '{') continue
      try {
        JSON.parse(l.slice(pos, i + 1))
        end = i + 1
        break
      } catch {}
    }
    if (end < 0) return { parts, cut: true }
    parts.push(l.slice(pos, end))
    pos = end
  }
  return { parts, cut: false }
}
export function parseHistory(text, name) {
  const out = { records: [], lines: [], cut: false, rewrite: text !== '' && !text.endsWith('\n') }
  const lines = text.split('\n')
  const last = lines.findLastIndex(Boolean)
  lines.forEach((l, i) => {
    if (!l) return
    let r
    try {
      JSON.parse(l)
      r = { parts: [l], cut: false }
    } catch {
      r = recoverLine(l)
      if (r.cut && i !== last) throw new Error(`${name} line ${i + 1} is not JSON: repair it first`)
      out.rewrite = true
      out.cut ||= r.cut
    }
    for (const part of r.parts) {
      out.records.push(JSON.parse(part))
      out.lines.push(part)
    }
  })
  return out
}

// Only runs of the same kind on the same machine and system compare (one
// machine may start more than one); a record that names no system is from
// before macOS and Linux were measured
const KIND = ['machine', 'server', 'deep', 'idleMinutes', 'intervalSeconds', 'rounds']
export const comparable = (history, run) => history.filter((r) => KIND.every((k) => r[k] === run[k]) && systemOf(r) === systemOf(run))
const systemOf = (r) => r.platform ?? 'windows'
// The latest of them that measured the scenario validly: not marked invalid
// in results.jsonl, and on a server known to have stayed up through it
export const latestValid = (runs, name) => runs.findLast((r) => r.scenarios?.[name] && !r.scenarios[name].invalid && r.scenarios[name].serverRestarted === false)

export const fmt = (v) => (v === undefined || v === null || v === '' ? '–' : String(v))
// A Markdown table as dprint lays it out (make fmt-check): the first column
// to the left, the numbers to the right, every column padded to its widest
export function mdTable(rows) {
  const cells = rows.map((r) => r.map(String))
  const w = cells[0].map((_, i) => Math.max(3, ...cells.map((r) => r[i].length)))
  const line = (r) => `| ${r.map((c, i) => (i ? c.padStart(w[i]) : c.padEnd(w[i]))).join(' | ')} |`
  const rule = `| ${w.map((n, i) => (i ? `${'-'.repeat(n - 1)}:` : '-'.repeat(n))).join(' | ')} |`
  return [line(cells[0]), rule, ...cells.slice(1).map(line)]
}
// The same rows for a terminal
export function textTable(rows) {
  const widths = rows[0].map((_, i) => Math.max(...rows.map((r) => r[i].length)))
  return rows.map((r) => r.map((c, i) => c.padEnd(widths[i])).join('  ').trimEnd()).join('\n')
}

const API_COLUMNS = [
  ['Requests/min', 'perMin'],
  ['KB/min', 'kbPerMin'],
  ['Median (ms)', 'medianMs'],
  ['p95 (ms)', 'p95Ms'],
]
const API_HEAD = ['API', ...API_COLUMNS.map(([title]) => title)]
// A record's tables: names as code, or the * of two Go methods would read as
// emphasis
const code = (name) => `\`${name}\``
export const apiRows = (apis) => [API_HEAD, ...Object.entries(apis).map(([name, a]) => [code(name), ...API_COLUMNS.map(([, k]) => fmt(a[k]))])]

// Now, with what it was: – for a number the earlier run does not hold. before
// is undefined when there is no earlier run at all.
const was = (now, before, compared) => (compared ? `${fmt(now)} (was ${fmt(before)})` : fmt(now))

// A scenario's APIs against those of before, the same scenario of an earlier
// run (undefined: none). An API only one of the two asked for shows 0 requests
// in the other; a record older than these numbers shows – in each.
export function apiComparison(apis, before) {
  const names = [...new Set([...Object.keys(apis), ...Object.keys(before?.apis ?? {})])]
  const none = { perMin: 0, kbPerMin: 0 }
  return [
    API_HEAD,
    ...names.map((name) => {
      const now = apis[name] ?? none
      const then = before?.apis && (before.apis[name] ?? none)
      return [name, ...API_COLUMNS.map(([, k]) => was(now[k], then?.[k], before))]
    }),
  ]
}

const PROFILE_LISTS = [
  ['self', 'Function, its own time'],
  ['termote', "Termote's function, with what it calls"],
]
const CPU_HEAD = 'CPU (% of one core)'
export const profileRows = (profile) => PROFILE_LISTS.map(([key, title]) => [[title, CPU_HEAD], ...profile[key].map((f) => [code(f.name), String(f.cpuPct)])])

// A scenario's profile against that of before (as in apiComparison). – also
// for a function that was not among the earlier run's top ones: how much it
// used then is not in the record.
export function profileComparison(profile, before) {
  return PROFILE_LISTS.map(([key, title]) => {
    const then = new Map((before?.profile?.[key] ?? []).map((f) => [f.name, f.cpuPct]))
    return [
      [title, CPU_HEAD],
      ...(key === 'self' ? [['All of the server', was(profile.cpuPct, before?.profile?.cpuPct, before)]] : []),
      ...profile[key].map((f) => [f.name, was(f.cpuPct, then.get(f.name), before)]),
    ]
  })
}
