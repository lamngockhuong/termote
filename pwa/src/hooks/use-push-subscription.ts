import { useCallback, useEffect, useRef, useState } from 'react'
import type { NotifyDoneMode } from '../utils/agent-notify'
import { notifyWorkerReady } from '../utils/notify-permission'
import { keepNotifyDoneForWorker } from '../utils/notify-prefs'
import {
  pushSupported,
  removePushSubscription,
  repairPushSubscription,
  subscribeInGesture,
} from '../utils/push-subscription'
import { getPushKey } from './use-mux-api'

// A visible page tells the server about this device again this often (and
// when it is shown after at least as long), so a subscription the server
// dropped or a key it replaced is noticed.
export const REPAIR_EVERY_MS = 10 * 60_000
// A changed doneMode the server was not told of is sent again this long
// after, while the page is shown.
export const MODE_RETRY_MS = 30_000

interface Options {
  // The server sends Web Push (caps.push)
  available: boolean
  // Notify when an agent needs me
  enabled: boolean
  // Which finished turns reach this device (saved with its subscription)
  notifyDone?: NotifyDoneMode
}

// This device's Web Push subscription. pushActive is true only while the
// server confirmed the last subscribe: the page then leaves notifications to
// the push. The key, the registration and the worker's version are read
// ahead, so a click can subscribe without waiting on anything (iOS allows it
// only in the gesture). Nothing subscribes while the active worker lacks the
// push handler: a push it cannot show would cost the permission on Safari.
export function usePushSubscription({
  available,
  enabled,
  notifyDone = 'always',
}: Options) {
  const [pushActive, setPushActive] = useState(false)
  // The mode each subscribe sends, read as it is sent.
  const modeRef = useRef(notifyDone)
  modeRef.current = notifyDone
  // The mode the last request sent, and whether a change of mode still
  // waits for the server to confirm one.
  const sentModeRef = useRef<NotifyDoneMode>(undefined)
  const modeDirtyRef = useRef(false)
  const retryRef = useRef<ReturnType<typeof setTimeout>>(undefined)
  const doneMode = useCallback(() => {
    sentModeRef.current = modeRef.current
    return modeRef.current
  }, [])
  // What a click needs, read ahead: the registration, the server key, and
  // whether the active worker has the push handler.
  const aheadRef = useRef<{
    reg: ServiceWorkerRegistration
    key: string
    worker: boolean
  }>(undefined)
  const lastRepairRef = useRef(0)
  // A newer run makes an older one's answer stale.
  const runRef = useRef(0)
  // The subscribe a click started, the removal, or the last repair: a
  // repair waits for it, rather than subscribing a second time outside the
  // gesture or racing the request before it.
  const pendingRef = useRef<Promise<unknown>>(Promise.resolve())
  // Clicks that turned it on, to tell whether one came during a removal.
  const enablesRef = useRef(0)
  const on = available && enabled && pushSupported()

  const readAhead = useCallback(async () => {
    const reg = await navigator.serviceWorker.ready
    const [key, worker] = await Promise.all([getPushKey(), notifyWorkerReady()])
    const ahead = { reg, key, worker }
    aheadRef.current = ahead
    return ahead
  }, [])

  // A confirmed subscribe that sent the current mode settles a change of
  // it; otherwise one waiting is sent again in MODE_RETRY_MS.
  const settleMode = useCallback((ok: boolean, retry: () => void) => {
    clearTimeout(retryRef.current)
    if (ok && sentModeRef.current === modeRef.current) {
      modeDirtyRef.current = false
      return
    }
    if (!modeDirtyRef.current) return
    retryRef.current = setTimeout(() => {
      if (document.visibilityState === 'visible') retry()
    }, MODE_RETRY_MS)
  }, [])

  const repair = useCallback(async () => {
    const run = ++runRef.current
    lastRepairRef.current = Date.now()
    // One request after the other: a repair under way (a mode changed
    // during it) reaches the server before this one, never after it.
    const before = pendingRef.current
    let finish = () => {}
    pendingRef.current = new Promise<void>((resolve) => {
      finish = resolve
    })
    let ok = false
    try {
      await before.catch(() => {})
      const { reg, key, worker } = await readAhead()
      ok = worker && (await repairPushSubscription(reg, key, doneMode))
    } catch {
      // No registration or key: not active
    } finally {
      finish()
    }
    if (run !== runRef.current) return
    setPushActive(ok)
    settleMode(ok, repair)
  }, [readAhead, doneMode, settleMode])

  // The worker sends the mode with a subscription it makes again.
  useEffect(() => {
    void keepNotifyDoneForWorker(notifyDone)
  }, [notifyDone])

  // Read ahead for the click while the setting is still off.
  useEffect(() => {
    if (available && pushSupported()) readAhead().catch(() => {})
  }, [available, readAhead])

  // On load, whenever push or the setting turns on, every REPAIR_EVERY_MS
  // while shown, and when shown again after as long. The key is read again
  // each time, so one the server replaced is noticed.
  useEffect(() => {
    if (!on) {
      runRef.current++
      clearTimeout(retryRef.current)
      setPushActive(false)
      return
    }
    repair()
    const due = () =>
      document.visibilityState === 'visible' &&
      Date.now() - lastRepairRef.current >= REPAIR_EVERY_MS
    const onVisible = () => {
      if (due()) repair()
    }
    const timer = setInterval(onVisible, REPAIR_EVERY_MS)
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      clearInterval(timer)
      clearTimeout(retryRef.current)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [on, repair])

  // A changed mode is told to the server through a repair, which waits for
  // a subscribe under way and makes an older run's answer stale.
  const lastModeRef = useRef(notifyDone)
  useEffect(() => {
    if (lastModeRef.current === notifyDone) return
    lastModeRef.current = notifyDone
    if (!on) return
    modeDirtyRef.current = true
    repair()
  }, [notifyDone, on, repair])

  // Called in the click that turned the setting on, right after the
  // permission: subscribe is its first await.
  const enable = useCallback(() => {
    const ahead = aheadRef.current
    if (!ahead?.worker) return Promise.resolve(false)
    const run = ++runRef.current
    enablesRef.current++
    lastRepairRef.current = Date.now()
    const done = subscribeInGesture(ahead.reg, ahead.key, doneMode).then(
      (ok) => {
        if (run === runRef.current) {
          setPushActive(ok)
          settleMode(ok, repair)
        }
        return ok
      },
    )
    pendingRef.current = done
    return done
  }, [doneMode, settleMode, repair])

  // Turned off, or logging out. A repair waits for the removal; a click
  // that turned it on again meanwhile may have had its subscription undone
  // by it, and a repair then puts it back.
  const disable = useCallback(async () => {
    runRef.current++
    const enables = enablesRef.current
    setPushActive(false)
    const removed = removePushSubscription(aheadRef.current?.reg)
    pendingRef.current = removed
    await removed
    if (enablesRef.current !== enables) repair()
  }, [repair])

  return { pushActive, enable, disable }
}
