import type { AgentEventKind } from './agent-notify'

// What the in-app banner shows for an agent that needs the user while the
// page is on screen. The caller words it (title, detail), leaving out a
// hidden workspace's name as a notification does.
export interface AgentBannerNotice {
  kind: AgentEventKind
  // The pane's id, on machine ('' or missing: the machine open)
  pane: string
  title: string
  detail: string
  // The agent's name, for its logo
  agent?: string
  // The pane's link (#/s/...)
  link: string
  machine?: string
  // The machine's name, shown when the pane is on another one
  machineName?: string
}

// Shows a notice; false when it cannot be shown, so the caller notifies
// instead.
type Listener = (notice: AgentBannerNotice) => boolean

// The same pane and kind again within this long (ms) is the same alert,
// told twice (the page and a push, or two polls).
export const BANNER_DEDUPE_MS = 400

let listener: Listener | null = null
const lastShown = new Map<string, number>()

// The banner on screen (components/agent-banner.tsx) listens here; there is
// one. Returns the call that stops listening.
export function onAgentBanner(l: Listener): () => void {
  listener = l
  return () => {
    if (listener === l) listener = null
  }
}

// Shows notice in the banner. False when nothing listens or the banner
// cannot show it; true when it shows, or showed the same alert just now.
export function showAgentBanner(notice: AgentBannerNotice): boolean {
  if (!listener) return false
  const now = Date.now()
  for (const [k, at] of lastShown)
    if (now - at >= BANNER_DEDUPE_MS) lastShown.delete(k)
  const key = `${notice.machine ?? ''}/${notice.pane}/${notice.kind}`
  if (lastShown.has(key)) return true
  const shown = listener(notice)
  if (shown) lastShown.set(key, now)
  return shown
}
