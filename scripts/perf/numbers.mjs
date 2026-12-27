// The numbers of a record: what the samples of an idle window come to.

export function round(v, d = 1) {
  const m = 10 ** d
  return Math.round(v * m) / m
}

// Least-squares slope of (t ms, v) in units per minute
export function slopePerMin(points) {
  if (points.length < 2) return 0
  const n = points.length
  const xs = points.map((p) => p[0] / 60000)
  const mx = xs.reduce((a, b) => a + b, 0) / n
  const my = points.reduce((a, p) => a + p[1], 0) / n
  let num = 0
  let den = 0
  for (let i = 0; i < n; i++) {
    num += (xs[i] - mx) * (points[i][1] - my)
    den += (xs[i] - mx) ** 2
  }
  return den ? num / den : 0
}
// Per process kind over the idle window: private MB at its start and end,
// growth in MB a minute, commit at its end, CPU average and peak
export function summarize(samples, from, to) {
  const win = samples.filter((s) => s.t >= from && s.t <= to)
  // A sample's CPU covers the interval since the previous one: only those
  // that began inside the window count (not the forced GC just before it)
  const cpuWin = samples.filter((s, i) => i > 0 && samples[i - 1].t >= from && s.t <= to)
  const kinds = new Set(win.flatMap((s) => Object.keys(s.kinds)))
  const total = (s) => Object.values(s.kinds).reduce((a, r) => a + r.privateMB, 0)
  const rows = {}
  for (const k of [...kinds].sort()) {
    // Every sample of the window: a kind a sample does not hold (its last
    // process ended, or its first has not started) counts as zero there
    const pts = win
    const of = (smp) => smp.kinds[k] ?? { count: 0, privateMB: 0, commitMB: 0, cpuPct: 0 }
    const cpu = cpuWin.map((smp) => of(smp).cpuPct)
    rows[k] = {
      count: of(pts.at(-1)).count,
      startMB: of(pts[0]).privateMB,
      endMB: of(pts.at(-1)).privateMB,
      mbPerMin: round(slopePerMin(pts.map((smp) => [smp.t, of(smp).privateMB])), 2),
      commitMB: of(pts.at(-1)).commitMB,
      cpuAvg: round(cpu.reduce((a, b) => a + b, 0) / (cpu.length || 1), 1),
      cpuPeak: round(Math.max(0, ...cpu), 1),
    }
  }
  const tot = win.map((s) => [s.t, total(s)])
  const cpuTot = cpuWin.map((s) => Object.values(s.kinds).reduce((a, r) => a + r.cpuPct, 0))
  rows.total = {
    count: win.length ? Object.values(win.at(-1).kinds).reduce((a, r) => a + r.count, 0) : 0,
    startMB: round(tot[0]?.[1] ?? 0),
    endMB: round(tot.at(-1)?.[1] ?? 0),
    mbPerMin: round(slopePerMin(tot), 2),
    commitMB: round(win.length ? Object.values(win.at(-1).kinds).reduce((a, r) => a + r.commitMB, 0) : 0),
    cpuAvg: round(cpuTot.reduce((a, b) => a + b, 0) / (cpuTot.length || 1), 1),
    cpuPeak: round(Math.max(0, ...cpuTot), 1),
  }
  return rows
}
