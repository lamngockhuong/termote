import { isDesktop } from './desktop'

// Open on your phone (desktop/internal/core/phone_page.go): GET lists where a
// phone reaches the Termote the app reaches, POST .../pair makes a pairing
// code for one of those addresses after the user agreed in the app's native
// dialog, POST /desktop/password shows the saved password after one. The page
// sends an address's index and typed values only, never a URL; the app builds
// the link itself. desktop-net.ts adds the app's token.
export const PHONE_ADDRESSES_PATH = '/desktop/phone/addresses'
export const PHONE_PAIR_PATH = '/desktop/phone/pair'
export const PASSWORD_PATH = '/desktop/password'

export type AddressKind = 'lan' | 'tailnet' | 'tailscale' | 'cloudflare'

export interface PhoneAddress {
  url: string
  kind: AddressKind
  // The network interface of a LAN address, '' unknown
  iface: string
  // A QR code of the address alone (a PNG data URL), '' without one
  qr: string
}

export interface PhoneAddresses {
  running: boolean
  web: boolean
  lan: boolean
  // Sign-in is on: a code pairs a device, there is a password
  auth: boolean
  // A WSL distro in NAT mode: no phone reaches it until WSL is mirrored
  wslNat: boolean
  // Addresses of virtual interfaces (Docker, a VM, a VPN) left out
  hidden: number
  addresses: PhoneAddress[]
}

export type PhoneRole = 'full' | 'view'

// How long the new device stays signed in, as `termote pair --expires` takes it
export const PHONE_EXPIRES = ['1d', '7d', '30d', '90d', 'never'] as const
export type PhoneExpires = (typeof PHONE_EXPIRES)[number]

export interface PhonePairRequest {
  address: number
  role: PhoneRole
  name: string
  expires: PhoneExpires
}

export interface PhoneCode {
  code: string
  url: string
  qr: string
  role: PhoneRole
  // Seconds until the code stops working
  expiresIn: number
  // Seconds the device stays signed in once paired, 0 for no limit
  validFor: number
}

// Why a request did not go through: a code of the app's (not_full,
// signin_off, limit, ...), the CLI's own line, or it failed
export type PhoneError =
  | { kind: 'refused'; code: string; message: string }
  | { kind: 'failed'; message?: string }

export type PhoneAddressesRead =
  | { kind: 'ok'; addresses: PhoneAddresses }
  | PhoneError

export type PhonePairResult =
  | { kind: 'cancelled' }
  | { kind: 'ok'; code: PhoneCode }
  | PhoneError

export type PasswordResult =
  | { kind: 'cancelled' }
  | { kind: 'ok'; user: string; password: string }
  | PhoneError

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function num(v: unknown): number {
  return typeof v === 'number' && Number.isFinite(v) ? v : 0
}

const KINDS: readonly string[] = ['lan', 'tailnet', 'tailscale', 'cloudflare']

// readAddresses types every field of the app's answer; an address of an
// unknown kind reads as a LAN one, so the list keeps its order and each entry
// the index the app gave it
export function readAddresses(v: unknown): PhoneAddresses {
  const d = (v && typeof v === 'object' ? v : {}) as Record<string, unknown>
  const list = Array.isArray(d.addresses) ? d.addresses : []
  return {
    running: d.running === true,
    web: d.web === true,
    lan: d.lan === true,
    auth: d.auth === true,
    wslNat: d.wslNat === true,
    hidden: num(d.hidden),
    addresses: list.map((a) => {
      const e = (a && typeof a === 'object' ? a : {}) as Record<string, unknown>
      const kind = str(e.kind)
      return {
        url: str(e.url),
        kind: (KINDS.includes(kind) ? kind : 'lan') as AddressKind,
        iface: str(e.iface),
        qr: str(e.qr),
      }
    }),
  }
}

// desktopRequest sends one request to the app's own route: GET without a
// body, else POST of body as JSON. A refusal of the app's (a code other than
// failed) reads as refused, anything else as failed
export async function desktopRequest(
  path: string,
  body?: object,
): Promise<
  { ok: true; d: Record<string, unknown> } | { ok: false; e: PhoneError }
> {
  if (!isDesktop()) return { ok: false, e: { kind: 'failed' } }
  try {
    const res = await fetch(
      path,
      body
        ? {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
            cache: 'no-store',
          }
        : { cache: 'no-store' },
    )
    const d = (await res.json().catch(() => ({}))) as Record<string, unknown>
    if (!res.ok) {
      const code = str(d.code)
      const message = str(d.error)
      return {
        ok: false,
        e:
          code && code !== 'failed'
            ? { kind: 'refused', code, message }
            : { kind: 'failed', message: message || undefined },
      }
    }
    return { ok: true, d }
  } catch {
    return { ok: false, e: { kind: 'failed' } }
  }
}

// Lists where a phone reaches Termote; failed outside the desktop app
export async function fetchPhoneAddresses(): Promise<PhoneAddressesRead> {
  const r = await desktopRequest(PHONE_ADDRESSES_PATH)
  if (!r.ok) return r.e
  return { kind: 'ok', addresses: readAddresses(r.d) }
}

// Makes a pairing code for the address at req.address, once the user agreed
export async function pairPhone(
  req: PhonePairRequest,
): Promise<PhonePairResult> {
  const r = await desktopRequest(PHONE_PAIR_PATH, req)
  if (!r.ok) return r.e
  if (r.d.made !== true) return { kind: 'cancelled' }
  const role = r.d.role === 'full' ? 'full' : 'view'
  return {
    kind: 'ok',
    code: {
      code: str(r.d.code),
      url: str(r.d.url),
      qr: str(r.d.qr),
      role,
      expiresIn: num(r.d.expiresIn),
      validFor: num(r.d.validFor),
    },
  }
}

// Shows the saved password, once the user agreed
export async function showPassword(): Promise<PasswordResult> {
  const r = await desktopRequest(PASSWORD_PATH, {})
  if (!r.ok) return r.e
  if (r.d.shown !== true) return { kind: 'cancelled' }
  return { kind: 'ok', user: str(r.d.user), password: str(r.d.password) }
}
