import type { Session, SessionGroup } from '../types/session'

// The desktop app's "next waiting agent" shortcut (desktop/shortcuts.go):
// the page picks the pane to open, after the one on screen in the
// sidebar's order and round to the start again. A pane waits as the badge
// counts it (utils/app-badge.ts): its agent is blocked or done. Workspaces
// hidden on this device are never opened.

// A pane to open: a tab without its panes listed opens on its own pane
export interface PaneTarget {
  sessionId: string
  paneId?: string
}

interface Entry extends PaneTarget {
  waiting: boolean
}

function waits(status: string | undefined): boolean {
  return status === 'blocked' || status === 'done'
}

// The tabs in the sidebar's order: by workspace, then any tab of none
function sidebarOrder(sessions: Session[], groups: SessionGroup[]): Session[] {
  const known = new Set(groups.map((g) => g.id))
  return [
    ...groups.flatMap((g) => sessions.filter((s) => s.groupId === g.id)),
    ...sessions.filter((s) => !s.groupId || !known.has(s.groupId)),
  ]
}

// The next pane that waits after currentPaneId (the first one when it is
// not listed); the current pane itself only when no other waits
export function nextWaiting(
  sessions: Session[],
  groups: SessionGroup[],
  currentPaneId: string | undefined,
  hidden: ReadonlySet<string>,
): PaneTarget | undefined {
  const entries: Entry[] = sidebarOrder(sessions, groups)
    .filter((s) => !s.groupId || !hidden.has(s.groupId))
    .flatMap((s) =>
      s.panes?.length
        ? s.panes.map((p) => ({
            sessionId: s.id,
            paneId: p.id,
            waiting: waits(p.agentStatus),
          }))
        : [
            {
              sessionId: s.id,
              paneId: s.paneId,
              waiting: waits(s.agentStatus),
            },
          ],
    )
  const at = entries.findIndex(
    (e) => currentPaneId !== undefined && e.paneId === currentPaneId,
  )
  for (let i = 1; i <= entries.length; i++) {
    const e = entries[(at + i) % entries.length]
    if (e.waiting) return { sessionId: e.sessionId, paneId: e.paneId }
  }
  return undefined
}
