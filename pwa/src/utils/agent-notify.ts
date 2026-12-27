import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { AgentStatus, Session, SessionGroup } from '../types/session'
import { formatDeepLink } from './deep-link'
import { UNSAFE_CHARS } from './unsafe-chars'

// When an agent needs the user: its dialog opened (blocked) or its turn ended
// (done). The same rule runs on the server for Web Push
// (server/push_watch.go); both read server/testdata/agent-transitions.json.

export type AgentEventKind = 'blocked' | 'done'

export interface AgentEvent {
  kind: AgentEventKind
  groupId?: string
  tabId: string
  paneId: string
  agentName?: string
  // For done: how long the agent worked (ms) before the turn ended, from
  // the server's since; null when that is unknown.
  worked?: number | null
}

// What the page remembers of a pane: its last known status and when that
// status began, as the server reported it. One entry, so a pane remap moves
// both together.
export interface PaneStatusEntry {
  status: AgentStatus
  since?: string
  firstSeen?: boolean
  // Blocked, and a snapshot at (ms) had this newer since: another with it
  // DIALOG_SETTLE_MS later and the dialog is a new one (newDialog)
  again?: { since?: string; at: number }
}

// How long a newer blocked since must hold before it counts as a new dialog:
// the page may read twice in a moment, or look at one snapshot again.
const DIALOG_SETTLE_MS = 1000

// A turn of at least this long (ms) is a long one.
export const LONG_TURN_MS = 60_000

export type NotifyDoneMode = 'off' | 'long' | 'always'

// Whether a done event that worked this long notifies in mode. An unknown
// length notifies, so a real alert is never lost.
export function doneAllowed(
  mode: NotifyDoneMode | string,
  worked: number | null | undefined,
): boolean {
  if (mode === 'off') return false
  if (mode !== 'long') return true
  return worked == null || worked >= LONG_TURN_MS
}

// The working stretch that ended in next: since of next minus since of the
// working status before it. Time blocked on the user is not in it, as a
// working status after a dialog has a since of its own. Null when either is
// missing, the working one was first seen already in it, or it goes back.
export function workedMs(
  last: PaneStatusEntry | undefined,
  next: PaneStatusEntry,
): number | null {
  if (last?.status !== 'working' || last.firstSeen) return null
  if (!last.since || !next.since) return null
  const ms = Date.parse(next.since) - Date.parse(last.since)
  return Number.isFinite(ms) && ms >= 0 ? ms : null
}

// The kind a status change raises, if any. A first sighting raises nothing.
export function transitionKind(
  prev: AgentStatus | undefined,
  next: AgentStatus,
): AgentEventKind | undefined {
  if (!prev) return undefined
  if (next === 'blocked' && prev !== 'blocked') return 'blocked'
  if (prev === 'working' && (next === 'done' || next === 'idle')) return 'done'
  return undefined
}

// A pane blocked in two snapshots in a row: the dialog is another one when
// its since is newer, as the one before was answered in between. It is told
// once two snapshots apart show it, since the status may lag just after an answer.
// The server's rule is the same (newDialog in server/push_watch.go).
function newDialog(
  last: PaneStatusEntry & { since: string },
  seen: PaneStatusEntry,
  now: number,
): { entry: PaneStatusEntry; asked: boolean } {
  const { again, ...entry } = last
  const ms = Date.parse(seen.since ?? '') - Date.parse(last.since)
  if (seen.firstSeen || !(ms > 0)) return { entry, asked: false }
  if (!again || seen.since !== again.since)
    return {
      entry: { ...entry, again: { since: seen.since, at: now } },
      asked: false,
    }
  if (now - again.at < DIALOG_SETTLE_MS) return { entry: last, asked: false }
  return { entry: seen, asked: true }
}

// Last known status of every pane, and what the new snapshot raised. An
// agent with no status (one starting) keeps its last known one; a pane with
// no agent, or no longer listed, is forgotten, so a new agent there is a
// first sighting.
export function agentTransitions(
  prev: ReadonlyMap<string, PaneStatusEntry>,
  sessions: readonly Session[],
  now = Date.now(),
): { next: Map<string, PaneStatusEntry>; events: AgentEvent[] } {
  const next = new Map<string, PaneStatusEntry>()
  const events: AgentEvent[] = []
  for (const s of sessions) {
    for (const p of s.panes ?? []) {
      const last = p.hasAgent ? prev.get(p.id) : undefined
      const seen: PaneStatusEntry | undefined = p.agentStatus && {
        status: p.agentStatus,
        since: p.agentSince,
        firstSeen: p.agentSinceFirstSeen,
      }
      // A status seen again keeps the since it began with: a read that
      // began before a newer one carries that one's since (the server's
      // activity tracker), which would cut the turn short.
      let entry =
        seen && last?.status === seen.status && last.since
          ? last
          : (seen ?? last)
      let kind = seen && transitionKind(last?.status, seen.status)
      if (
        seen?.status === 'blocked' &&
        last?.status === 'blocked' &&
        last.since
      ) {
        const d = newDialog({ ...last, since: last.since }, seen, now)
        entry = d.entry
        if (d.asked) kind = 'blocked'
      }
      if (entry) next.set(p.id, entry)
      if (seen && kind) {
        events.push({
          kind,
          groupId: s.groupId,
          tabId: s.id,
          paneId: p.id,
          agentName: p.agentName,
          ...(kind === 'done' && { worked: workedMs(last, seen) }),
        })
      }
    }
  }
  return { next, events }
}

export interface NotifyContext {
  // Notify when an agent needs me (notifications of the system)
  enabled: boolean
  permission: NotificationPermission | 'unsupported'
  // This device gets the same event by Web Push from the server: the
  // service worker routes it (public/notify-sw.js), and the page stays quiet
  pushActive: boolean
  // The in-app banner (inAppAlerts)
  inApp: boolean
  visible: boolean
  focused: boolean
  activePaneId?: string
}

export type AlertRoute = 'banner' | 'system'

// Whether a notification of the system may show.
export function systemAllowed(ctx: NotifyContext): boolean {
  return ctx.enabled && ctx.permission === 'granted'
}

// How the page tells of event, if at all. The page on screen (visible and
// focused) shows the banner, never for the pane the user is looking at; a
// page not on screen notifies. With push, the service worker does both.
export function alertRoute(
  event: AgentEvent,
  ctx: NotifyContext,
): AlertRoute | null {
  if (ctx.pushActive) return null
  if (ctx.visible && ctx.focused) {
    if (ctx.activePaneId === event.paneId) return null
    return ctx.inApp ? 'banner' : null
  }
  return systemAllowed(ctx) ? 'system' : null
}

const NAME_MAX = 64
// A name (group, tab, agent) made safe to show in a notification.
export function cleanName(name: string | undefined): string {
  return Array.from((name ?? '').replace(UNSAFE_CHARS, '').trim())
    .slice(0, NAME_MAX)
    .join('')
}

export interface NotificationContent {
  title: string
  options: NotificationOptions & {
    body: string
    renotify: boolean
    data: { hash: string }
  }
}

export function notificationTitle(
  kind: AgentEventKind,
  t: Translate<MessageKey>,
): string {
  return t(
    kind === 'blocked' ? 'dialogs.notify.blocked' : 'dialogs.notify.done',
  )
}

// Names only: no screen or transcript text. A tab nobody named goes by the
// title Claude Code or Codex gave its conversation, as the page shows it
// (autoName), cleaned as any name; no other pane title is used. The name the
// user gave the pane goes before the agent's, so two agents' panes read apart.
// A workspace hidden on this browser (hiddenGroupIds) leaves its name out and
// its tab keeps the backend's own, shown for a while or not: a title may name
// the project. public/notify-sw.js names a push the same way.
export function notificationContent(
  event: AgentEvent,
  sessions: readonly Session[],
  groups: readonly SessionGroup[],
  t: Translate<MessageKey>,
  hiddenGroupIds: ReadonlySet<string> = new Set(),
): NotificationContent {
  const tab = sessions.find((s) => s.id === event.tabId)
  const hidden = hiddenGroupIds.has(event.groupId ?? '')
  const group = hidden ? undefined : groups.find((g) => g.id === event.groupId)
  const tabShown = (!hidden && cleanName(tab?.autoName)) || cleanName(tab?.name)
  const paneName = tab?.panes?.find((p) => p.id === event.paneId)?.name
  const agent =
    cleanName(paneName) ||
    cleanName(event.agentName) ||
    t('dialogs.notify.agent')
  const place = [cleanName(group?.name), tabShown].filter(Boolean).join(' / ')
  const hash = event.groupId
    ? formatDeepLink({
        group: event.groupId,
        tab: event.tabId,
        pane: event.paneId,
      })
    : ''
  return {
    title: notificationTitle(event.kind, t),
    options: {
      body: place ? `${agent} · ${place}` : agent,
      tag: event.paneId,
      renotify: true,
      icon: '/pwa-192x192.png',
      badge: '/badge-96x96.png',
      data: { hash },
    },
  }
}
