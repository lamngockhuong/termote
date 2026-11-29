// The browser tab's (and installed app window's) title: what is open, the
// machine when it is another one, and a mark while an agent waits on you.

import type { SessionPane } from '../types/session'

export const WAITING_MARK = '●'

interface Parts {
  // The tab, file or view open; none while the tabs are loading
  target?: string
  // Another machine's label; none on this one
  machine?: string
  // An agent is blocked or ended a turn no one has seen
  waiting?: boolean
}

// What an agent's pane is on: the title the agent set (Claude Code names
// its task there), without the spinner or mark it leads with. None for a
// pane without an agent, whose shell's title (user@host: ~) names nothing.
export function agentTitle(
  pane: Pick<SessionPane, 'hasAgent' | 'title'> | undefined,
): string | undefined {
  if (!pane?.hasAgent || !pane.title) return undefined
  return pane.title.replace(/^[\p{So}\p{Sm}·*\s]+/u, '').trim() || undefined
}

export function pageTitle({ target, machine, waiting }: Parts): string {
  const name = [target, machine].filter(Boolean).join(' · ')
  const base = name ? `${name} · Termote` : 'Termote'
  return waiting ? `${WAITING_MARK} ${base}` : base
}
