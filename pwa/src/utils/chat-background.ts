import type { TranscriptEntry } from '../hooks/use-mux-api'

// What the agent left running in the background, for the Chat view's bar:
// the terminal says how many ("1 shell, 1 monitor"), the transcript which
// calls were started so (their background mark) and the server which of
// them have ended (their task-notification, Subagents.endedCalls). The
// newest that many not ended are named; a monitor's own call carries no
// background mark, so fewer may be named than the terminal counts.

export interface BackgroundJob {
  id: string
  // The model's description of the call, else its command or input
  label: string
  // When it started (ms), when the transcript says
  since?: number
}

// "1 shell, 1 monitor" → 2; "2 shells" → 2; nothing countable → 1
export function backgroundCount(what: string): number {
  const n = [...what.matchAll(/\d+/g)].reduce((s, m) => s + Number(m[0]), 0)
  return n > 0 ? n : 1
}

export function backgroundJobs(
  entries: TranscriptEntry[],
  count: number,
  ended: ReadonlySet<string>,
): BackgroundJob[] {
  const out: BackgroundJob[] = []
  for (let i = entries.length - 1; i >= 0 && out.length < count; i--) {
    const e = entries[i]
    const ts = e.ts ? Date.parse(e.ts) : Number.NaN
    for (let j = e.parts.length - 1; j >= 0 && out.length < count; j--) {
      const p = e.parts[j]
      if (p.kind !== 'tool' || !p.background) continue
      if (p.toolId && ended.has(p.toolId)) continue
      const label = (
        p.detail?.description ||
        p.detail?.command ||
        p.input ||
        p.tool ||
        ''
      )
        .split('\n')[0]
        .trim()
      out.push({
        id: p.toolId || `${e.id}:${j}`,
        label,
        since: Number.isNaN(ts) ? undefined : ts,
      })
    }
  }
  return out
}
