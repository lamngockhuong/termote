import { useSyncExternalStore } from 'react'

// The web address the desktop app's menu names on Copy <address>: another
// device reaches the server there while its web port is on. The app's Go
// side (main.go webAddressScript) puts it on the window and dispatches
// WEB_ADDRESS_EVENT when a page is ready and each time it changes; '' while
// there is none (web port off, server not running). A browser never gets
// one.

export const WEB_ADDRESS_EVENT = 'termote-desktop-web-address'

type AddressWindow = Window & { __termoteDesktopWebAddress?: unknown }

// The origin of an http or https address, '' for anything else: a link
// built on it takes no user info, path or query from the address.
function webOrigin(v: unknown): string {
  if (typeof v !== 'string') return ''
  try {
    const url = new URL(v)
    return url.protocol === 'https:' || url.protocol === 'http:'
      ? url.origin
      : ''
  } catch {
    return ''
  }
}

const subscribe = (cb: () => void) => {
  window.addEventListener(WEB_ADDRESS_EVENT, cb)
  return () => window.removeEventListener(WEB_ADDRESS_EVENT, cb)
}

const read = () =>
  webOrigin((window as AddressWindow).__termoteDesktopWebAddress)

export function useDesktopWebAddress(): string {
  return useSyncExternalStore(subscribe, read)
}
