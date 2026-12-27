import { isDesktop } from './desktop'

// The desktop app's start options (desktop/internal/core/start_options_page.go):
// GET reads the options the Termote the app reaches runs with, POST .../preview
// has its CLI check a change without applying it, POST applies one after the
// user agreed in the app's native dialog. The page sends typed values only;
// the app builds the command itself. desktop-net.ts adds the app's token.
export const START_OPTIONS_PATH = '/desktop/start-options'
export const START_OPTIONS_PREVIEW_PATH = '/desktop/start-options/preview'

// What `termote start --dry-run --json` prints: never a password
export interface StartOptions {
  user: string
  port: number
  web: boolean
  lan: boolean
  noAuth: boolean
  mux: string
  tailscale: string
  cloudflare: string
  proxyClientHeader: string
  allowHosts: string[]
  allowPaths: string[]
  allowLocalUsers: string[]
  allowHerdrNoAuth: boolean
  allowHcNoAuth: boolean
  hasService: boolean
  devicesWillSignOut: boolean
  // The backends --mux would take on that machine; undefined from a Termote
  // that predates the list
  availableMuxes?: string[]
  warnings: string[]
}

// The options that take a name, each with a switch of its own in Settings
export const REMOTE_NAMES = [
  'tailscale',
  'cloudflare',
  'proxyClientHeader',
] as const
export type RemoteName = (typeof REMOTE_NAMES)[number]

// What the app takes as a host name, perhaps with a port, and as a header
// (desktop/internal/core/start_options.go startHostRe, checkHost and
// startHeaderRe)
const HOST = /^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?(?::([0-9]{1,5}))?$/
const HEADER = /^[A-Za-z0-9][A-Za-z0-9-]{0,63}$/

// Whether the app would take v as the name of k
export function validName(k: RemoteName, v: string): boolean {
  if (k === 'proxyClientHeader') return HEADER.test(v)
  const m = v.length <= 253 ? HOST.exec(v) : null
  if (!m) return false
  const port = m[2] === undefined ? 1 : Number(m[2])
  return port >= 1 && port <= 65535
}

// The options, the OS that Termote runs on, the kind of change holding it
// ('' for none), and the names it ran with last ('' for none), which the app
// remembers: read only
export interface StartOptionsState {
  options: StartOptions
  goos: string
  busy: string
  lastNames: Record<RemoteName, string>
}

// A change: a field left out keeps its value; the lists are the whole list
// wanted; fresh sets a new password, generated, or password, as typed (the
// app hands it to Termote's CLI on its standard input, never its argv)
export type StartChange = Partial<
  Pick<
    StartOptions,
    | 'port'
    | 'web'
    | 'lan'
    | 'noAuth'
    | 'mux'
    | 'tailscale'
    | 'cloudflare'
    | 'proxyClientHeader'
    | 'allowHerdrNoAuth'
    | 'allowHcNoAuth'
    | 'user'
    | 'allowHosts'
    | 'allowPaths'
    | 'allowLocalUsers'
  >
> & { fresh?: boolean; password?: string }

// Why a request did not go through: a Termote too old for the app (update
// it), another change holds it, its CLI refused (its own line), a value the
// app refused, or it failed
export type StartOptionsError =
  | { kind: 'old' }
  | { kind: 'busy' }
  | { kind: 'refused'; message: string }
  | { kind: 'bad'; message: string }
  | { kind: 'failed'; message?: string }

export type StartOptionsRead =
  { kind: 'ok'; state: StartOptionsState } | StartOptionsError

export type StartOptionsPreview =
  { kind: 'ok'; next: StartOptions } | StartOptionsError

// How an apply ended: the user said no, or it ran (the devices signed out,
// and the app paired itself again, or could not: pairError is the sign-in
// screen's code)
export type StartOptionsApplied =
  | { kind: 'cancelled' }
  | {
      kind: 'done'
      devicesSignedOut: boolean
      paired: boolean
      pairError?: string
    }
  | StartOptionsError

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function strs(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((s) => typeof s === 'string') : []
}

// readOptions types every field of the CLI's answer
export function readOptions(v: unknown): StartOptions {
  const d = (v && typeof v === 'object' ? v : {}) as Record<string, unknown>
  return {
    user: str(d.user),
    port: typeof d.port === 'number' ? d.port : 0,
    web: d.web === true,
    lan: d.lan === true,
    noAuth: d.noAuth === true,
    mux: str(d.mux),
    tailscale: str(d.tailscale),
    cloudflare: str(d.cloudflare),
    proxyClientHeader: str(d.proxyClientHeader),
    allowHosts: strs(d.allowHosts),
    allowPaths: strs(d.allowPaths),
    allowLocalUsers: strs(d.allowLocalUsers),
    allowHerdrNoAuth: d.allowHerdrNoAuth === true,
    allowHcNoAuth: d.allowHcNoAuth === true,
    hasService: d.hasService === true,
    devicesWillSignOut: d.devicesWillSignOut === true,
    availableMuxes: Array.isArray(d.availableMuxes)
      ? strs(d.availableMuxes)
      : undefined,
    warnings: strs(d.warnings),
  }
}

function readNames(v: unknown): Record<RemoteName, string> {
  const d = (v && typeof v === 'object' ? v : {}) as Record<string, unknown>
  return {
    tailscale: str(d.tailscale),
    cloudflare: str(d.cloudflare),
    proxyClientHeader: str(d.proxyClientHeader),
  }
}

// errorOf reads a refusal of the app
function errorOf(
  status: number,
  d: Record<string, unknown>,
): StartOptionsError {
  const message = str(d.error)
  switch (d.code) {
    case 'old':
      return { kind: 'old' }
    case 'busy':
      return { kind: 'busy' }
    case 'cli_refused':
      return { kind: 'refused', message }
    case 'bad_change':
      return { kind: 'bad', message }
  }
  return status === 409
    ? { kind: 'busy' }
    : { kind: 'failed', message: message || undefined }
}

async function request(
  path: string,
  change?: StartChange,
): Promise<
  { ok: true; d: Record<string, unknown> } | { ok: false; e: StartOptionsError }
> {
  if (!isDesktop()) return { ok: false, e: { kind: 'failed' } }
  try {
    const res = await fetch(
      path,
      change
        ? {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(change),
          }
        : undefined,
    )
    const d = (await res.json().catch(() => ({}))) as Record<string, unknown>
    if (!res.ok) return { ok: false, e: errorOf(res.status, d) }
    return { ok: true, d }
  } catch {
    return { ok: false, e: { kind: 'failed' } }
  }
}

// Reads the options; failed outside the desktop app
export async function fetchStartOptions(): Promise<StartOptionsRead> {
  const r = await request(START_OPTIONS_PATH)
  if (!r.ok) return r.e
  return {
    kind: 'ok',
    state: {
      options: readOptions(r.d.options),
      goos: str(r.d.goos),
      busy: str(r.d.busy),
      lastNames: readNames(r.d.lastNames),
    },
  }
}

// Has the CLI check a change; nothing changes
export async function previewStartOptions(
  change: StartChange,
): Promise<StartOptionsPreview> {
  const r = await request(START_OPTIONS_PREVIEW_PATH, change)
  if (!r.ok) return r.e
  return { kind: 'ok', next: readOptions(r.d.next) }
}

// Applies a change once the user agreed in the app's dialog
export async function applyStartOptions(
  change: StartChange,
): Promise<StartOptionsApplied> {
  const r = await request(START_OPTIONS_PATH, change)
  if (!r.ok) return r.e
  if (r.d.applied !== true) return { kind: 'cancelled' }
  return {
    kind: 'done',
    devicesSignedOut: r.d.devicesSignedOut === true,
    paired: r.d.paired === true,
    pairError: str(r.d.pairError) || undefined,
  }
}
