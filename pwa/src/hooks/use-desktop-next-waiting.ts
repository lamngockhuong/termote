import { useEffect, useRef, useState } from 'react'
import type { Session, SessionGroup } from '../types/session'
import { nextWaiting, type PaneTarget } from '../utils/next-waiting'

// The page event of the desktop app's "next waiting agent" shortcut
// (nextWaitingEvent in desktop/shortcuts.go): it carries no data.
export const NEXT_WAITING_EVENT = 'termote-desktop-next-waiting'

// The longest wait for a fresh list of the panes before picking: a page
// left in a hidden window may hold an old one
export const NEXT_WAITING_REFRESH_MS = 2000

interface Options {
  // The desktop app only
  enabled: boolean
  // The page shows a machine's panes: its agents are never picked
  machine: boolean
  sessions: Session[]
  groups: SessionGroup[]
  activePaneId?: string
  hiddenIds: ReadonlySet<string>
  refresh: () => Promise<unknown>
  open: (target: PaneTarget) => void
  // No agent of this Termote waits
  onNone: () => void
}

// On the app's event, reads the panes again (at most
// NEXT_WAITING_REFRESH_MS), then opens the next one that waits after the
// pane on screen, or says none does.
export function useDesktopNextWaiting(options: Options) {
  const latest = useRef(options)
  latest.current = options
  // Counts the events whose fresh list arrived; each one picks once,
  // after the render that holds that list
  const [asked, setAsked] = useState(0)

  useEffect(() => {
    if (!options.enabled) return
    let gone = false
    const onEvent = () => {
      let timer: number | undefined
      const late = new Promise<void>((resolve) => {
        timer = window.setTimeout(resolve, NEXT_WAITING_REFRESH_MS)
      })
      // A refresh that throws or fails still lets the pick go on
      const fresh = Promise.resolve()
        .then(() => latest.current.refresh())
        .then(
          () => {},
          () => {},
        )
      void Promise.race([fresh, late]).then(() => {
        window.clearTimeout(timer)
        if (!gone) setAsked((n) => n + 1)
      })
    }
    window.addEventListener(NEXT_WAITING_EVENT, onEvent)
    return () => {
      gone = true
      window.removeEventListener(NEXT_WAITING_EVENT, onEvent)
    }
  }, [options.enabled])

  useEffect(() => {
    if (asked === 0) return
    const o = latest.current
    const target = o.machine
      ? undefined
      : nextWaiting(o.sessions, o.groups, o.activePaneId, o.hiddenIds)
    if (target) o.open(target)
    else o.onNone()
  }, [asked])
}
