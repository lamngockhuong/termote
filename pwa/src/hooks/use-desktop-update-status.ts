import { useCallback, useEffect, useRef, useState } from 'react'
import { isDesktop } from '../utils/desktop'
import {
  cancelUpdate,
  type DesktopUpdateStatus,
  IDLE_UPDATE,
  readUpdateStatus,
  restartForUpdate,
} from '../utils/desktop-update'
import { useUpdateCheck } from './use-update-check'

// The states that change on their own: read again every POLL_MS.
const ACTIVE = new Set([
  'confirming',
  'server',
  'app',
  'cancelling',
  'restarting',
])
export const POLL_MS = 1000

export interface DesktopUpdate {
  // What the bar shows: idle outside the desktop app, and while the user
  // hid the server's part
  status: DesktopUpdateStatus
  // Read again now, and go on reading while it changes (after the app's
  // dialog was answered)
  kick: () => void
  restart: () => Promise<void>
  // Cancels the app's download, hides a ready update or clears an ended
  // one; hides the server's part on this page only (it goes on)
  cancel: () => Promise<void>
}

// The desktop app's update, read once at mount (an update started before a
// reload), after each check for a newer release (the app may start to download
// its own on it) and every second while it changes; nothing while the page is
// hidden, read again once it shows.
export function useDesktopUpdateStatus(): DesktopUpdate {
  const desktop = isDesktop()
  const [status, setStatus] = useState<DesktopUpdateStatus>(IDLE_UPDATE)
  const [kicks, setKicks] = useState(0)
  // The server's part the user hid: shown again once the state moves on
  const [serverHidden, setServerHidden] = useState(false)
  const last = useRef(status.state)

  // biome-ignore lint/correctness/useExhaustiveDependencies: a kick reads again at once
  useEffect(() => {
    if (!desktop) return
    let stopped = false
    let timer: ReturnType<typeof setTimeout> | undefined
    // One read at a time: shown again during a read starts no second loop
    let reading = false
    const read = async () => {
      timer = undefined
      if (document.hidden || reading) return
      reading = true
      const s = await readUpdateStatus()
      reading = false
      if (stopped) return
      if (s) {
        last.current = s.state
        setStatus(s)
      }
      // A failed read goes on while the update changed last time
      if (ACTIVE.has(last.current) && timer === undefined)
        timer = setTimeout(read, POLL_MS)
    }
    const onVisible = () => {
      if (document.hidden || timer !== undefined) return
      void read()
    }
    void read()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      stopped = true
      if (timer !== undefined) clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [desktop, kicks])

  useEffect(() => {
    if (status.state !== 'server') setServerHidden(false)
  }, [status.state])

  const kick = useCallback(() => setKicks((k) => k + 1), [])

  const { checking } = useUpdateCheck()
  const wasChecking = useRef(checking)
  useEffect(() => {
    if (wasChecking.current && !checking) kick()
    wasChecking.current = checking
  }, [checking, kick])

  const restart = useCallback(async () => {
    await restartForUpdate()
    kick()
  }, [kick])
  const cancel = useCallback(async () => {
    if (status.state === 'server') {
      setServerHidden(true)
      return
    }
    await cancelUpdate()
    kick()
  }, [status.state, kick])

  return {
    status: serverHidden && status.state === 'server' ? IDLE_UPDATE : status,
    kick,
    restart,
    cancel,
  }
}
