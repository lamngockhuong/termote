// Notification permission, and whether the active service worker has the
// notification handlers (public/notify-sw.js) a click needs.

import { isDemo } from './demo'
import { isDesktop } from './desktop'

export type NotifySupport = NotificationPermission | 'unsupported'

// Answered by notify-sw.js; a worker from before it never answers, and one
// before 2 has no push handler (3: the settings push, 4: the job review
// push, 5: a hidden workspace's name left out of a push, 6: the worktree
// setup push, 7: the finished-turn choice kept when the browser renews the
// subscription, 8: a hidden workspace's job title left out of a push, 9: the
// push saying Termote could not start a job's agent, 10: the schedules'
// pushes).
export const NOTIFY_WORKER_VERSION = 11
const PING_TIMEOUT_MS = 500

// The demo registers no service worker and never asks for the permission;
// nor does the desktop app, which notifies from its own side.
export function notificationSupport(): NotifySupport {
  if (
    isDemo ||
    isDesktop() ||
    typeof Notification === 'undefined' ||
    !('serviceWorker' in navigator)
  ) {
    return 'unsupported'
  }
  return Notification.permission
}

type IosNavigator = Navigator & { standalone?: boolean }

// An iPhone or iPad (an iPad's Safari says Macintosh, with touch).
export function isIos(nav: IosNavigator = navigator): boolean {
  return (
    /iPhone|iPad|iPod/.test(nav.userAgent) ||
    (/Macintosh/.test(nav.userAgent) && nav.maxTouchPoints > 1)
  )
}

// Running as the app added to the Home Screen.
export function isStandalone(nav: IosNavigator = navigator): boolean {
  return (
    nav.standalone === true ||
    window.matchMedia?.('(display-mode: standalone)').matches === true
  )
}

// iPhone and iPad notify only from the app added to the Home Screen (iOS
// 16.4+); in Safari, Notification does not exist at all.
export function needsHomeScreenApp(nav: IosNavigator = navigator): boolean {
  return !isDemo && isIos(nav) && !isStandalone(nav)
}

// Called first thing in a click: Safari asks only from a user gesture.
export function requestNotify(): Promise<NotificationPermission> {
  return Notification.requestPermission()
}

// The active worker answers the ping. With registerType 'prompt' a worker
// from an older build can stay active until the page reloads.
export async function notifyWorkerReady(): Promise<boolean> {
  if (!('serviceWorker' in navigator)) return false
  const reg = await navigator.serviceWorker.getRegistration().catch(() => {})
  const worker = reg?.active
  if (!worker) return false
  return new Promise((resolve) => {
    const channel = new MessageChannel()
    const timer = setTimeout(() => {
      channel.port1.close()
      resolve(false)
    }, PING_TIMEOUT_MS)
    channel.port1.onmessage = (e: MessageEvent) => {
      clearTimeout(timer)
      channel.port1.close()
      resolve(e.data?.version === NOTIFY_WORKER_VERSION)
    }
    worker.postMessage({ type: 'termote-notify-ping' }, [channel.port2])
  })
}
