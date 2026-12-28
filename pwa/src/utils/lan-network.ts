import { isDesktop } from './desktop'

// The networks --lan is trusted on, as the server tells them
// (server/lan_network_monitor.go): what the snapshot and the machines list
// say of a network that is not trusted, and what Settings > LAN network
// reads. Never a router's address nor a MAC.

// Whether this client may trust the network: nobody can when it is not
// identified, and only the machine itself without sign-in
export type LanTrust = 'ok' | 'unidentified' | 'local_only'

export interface LanNetworkRef {
  // Names the network until the server starts again
  id: string
  trust: LanTrust
  noAuth: boolean
  // Other machines are refused now
  blocking: boolean
}

export interface TrustedLan {
  id: string
  subnet: string
  addedAt: string // RFC 3339
  inUse: boolean
}

export interface LanNetworkView {
  // trusted, unknown, unidentified, offline, unsupported or checking
  state: string
  block: boolean
  // The saved file cannot be used: nothing is trusted, blocking counts as on
  fileUnusable: boolean
  networks: TrustedLan[]
  // The network cards on a network that is not identified
  unidentified: { card: string; subnet: string }[]
  // The subnets whose devices can connect while blocking refuses the others;
  // empty with blocking off, when none can, or from an older server
  served: string[]
}

const record = (v: unknown): Record<string, unknown> =>
  v && typeof v === 'object' ? (v as Record<string, unknown>) : {}
const str = (v: unknown): string => (typeof v === 'string' ? v : '')
const records = (v: unknown): Record<string, unknown>[] =>
  Array.isArray(v) ? v.map(record) : []

// The untrusted network of an answer; undefined for none, which is all a
// server that predates it says
export function parseLanRef(v: unknown): LanNetworkRef | undefined {
  const d = record(v)
  const id = str(d.id)
  if (!id) return undefined
  return {
    id,
    // A reason this version does not know offers no button either
    trust:
      d.trust === 'ok' || d.trust === 'local_only' ? d.trust : 'unidentified',
    noAuth: d.noAuth === true,
    blocking: d.blocking === true,
  }
}

export function sameLanRef(a?: LanNetworkRef, b?: LanNetworkRef): boolean {
  return (
    a?.id === b?.id &&
    a?.trust === b?.trust &&
    a?.noAuth === b?.noAuth &&
    a?.blocking === b?.blocking
  )
}

// What there is to show: nothing on a system that does not show Termote its
// networks, unless blocking is saved as on there, without effect
export const shownLanView = (v: LanNetworkView): LanNetworkView | null =>
  v.state === 'unsupported' && !v.block ? null : v

export function parseLanView(v: unknown): LanNetworkView {
  const d = record(v)
  return {
    state: str(d.state) || 'unsupported',
    block: d.block === true,
    fileUnusable: d.fileUnusable === true,
    networks: records(d.networks).map((n) => ({
      id: str(n.id),
      subnet: str(n.subnet),
      addedAt: str(n.addedAt),
      inUse: n.inUse === true,
    })),
    unidentified: records(d.unidentified).map((n) => ({
      card: str(n.card),
      subnet: str(n.subnet),
    })),
    served: Array.isArray(d.served) ? d.served.map(str).filter(Boolean) : [],
  }
}

// Whether anyone on the network controls the machine: no sign-in, and
// nothing refuses them
export const lanDanger = (n: LanNetworkRef) => n.noAuth && !n.blocking

// "Later" on the banner, for this tab: each network's id, and whether other
// machines were refused then. Put off while they were, the banner is back
// once they are let in. The latest few are kept: one place has another id
// while its router does not answer.
const LATER_MAX = 8
const LATER_KEY = 'termote-lan-later'
const BLOCKING = ':blocking'

export const lanLaterKey = (n: LanNetworkRef) =>
  n.id + (n.blocking ? BLOCKING : '')

export function readLanLater(): string[] {
  try {
    return (sessionStorage.getItem(LATER_KEY) ?? '').split(' ').filter(Boolean)
  } catch {
    return []
  }
}

// The keys put off once key is too; kept by the page alone without storage
export function saveLanLater(later: string[], key: string): string[] {
  const next = [...later.filter((k) => k !== key), key].slice(-LATER_MAX)
  try {
    sessionStorage.setItem(LATER_KEY, next.join(' '))
  } catch {
    // Until the page is loaded again
  }
  return next
}

// Whether later puts n's banner off; never one that says anyone may control
// the machine
export function lanPutOff(n: LanNetworkRef, later: string[]): boolean {
  if (lanDanger(n)) return false
  return later.includes(n.id) || (n.blocking && later.includes(n.id + BLOCKING))
}

type PageLocation = Pick<Location, 'protocol' | 'hostname'>

// Whether this page reaches Termote's own port from another machine, so that
// LAN access off cuts it and blocking may: the server judges the address this
// device comes from, which the page cannot know. Termote serves plain HTTP only: HTTPS
// means a proxy (Tailscale, a Cloudflare Tunnel) that connects from the
// machine itself, as a loopback address and the desktop app do.
export function opensOverLan(loc: PageLocation = window.location): boolean {
  if (isDesktop() || loc.protocol !== 'http:') return false
  const host = loc.hostname
  return !(
    host === 'localhost' ||
    host.endsWith('.localhost') ||
    host === '[::1]' ||
    /^127(\.\d+){3}$/.test(host)
  )
}
