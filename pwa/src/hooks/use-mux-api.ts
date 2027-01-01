import type { TabLayout } from '../types/session'
import type { NotifyDoneMode } from '../utils/agent-notify'
import { apiBase, currentMachine, LOCAL_API } from '../utils/api-base'
import { clearBadge } from '../utils/app-badge'
import {
  GATE_MAX_BYTES,
  type GateSlots,
  type GateStatus,
  parseGate,
  parseGateSlots,
  readUpTo,
} from '../utils/gate'
import {
  type LanNetworkRef,
  type LanNetworkView,
  parseLanRef,
  parseLanView,
  shownLanView,
} from '../utils/lan-network'

// /api/mux/* version this bundle speaks; must match apiVersion in
// server/mux.go. A server reporting another version gets a reload.
export const MUX_API_VERSION = 3

// A read the network swallows (a stalled connection, replies dropped on the
// way) fails after this long, body included, instead of waiting forever.
export const REQUEST_TIMEOUT_MS = 10_000

export interface MuxAgent {
  name: string
  status: string
  // When the status began (server time, RFC 3339); sinceFirstSeen: when
  // the server first saw the agent, already in it. Absent from an older
  // server.
  since?: string
  sinceFirstSeen?: boolean
  // herdr-core: what a blocked agent waits for (permission, question, auth,
  // other), the reason it gave in its own words (not sent to a view-only
  // device) and its 0-100 progress while working or blocked.
  kind?: string
  message?: string
  progress?: number
}

// A pane's foreground process: the first word of its name (never its
// arguments) and its directory.
export interface MuxProcess {
  name: string
  cwd?: string
}

// A metadata token a Herdr plugin or tool reported for a pane or workspace:
// plain text from outside Termote, cleaned and capped by the server, never
// sent to a view-only client.
export interface MuxMetaToken {
  key: string
  value: string
}

export interface MuxPane {
  id: string
  active: boolean
  title?: string
  // The name the user gave the pane (renamePane).
  name?: string
  agent?: MuxAgent
  process?: MuxProcess
  meta?: MuxMetaToken[]
}

export interface MuxTab {
  id: string
  // Names the same tab while its id changes (a tmux window id, @N: a move
  // shifts window indexes); Herdr's is the id. Absent from an older server.
  key?: string
  name: string
  // Nobody named the tab: its backend still names it itself (tmux's
  // automatic-rename, Herdr's number, Zellij's "Tab #n"). Absent from an
  // older server.
  autoNamed?: boolean
  active: boolean
  panes: MuxPane[]
  // Every pane's process, in pane order, when panes lists only some of them
  // (tmux: only the window's active pane).
  processes?: MuxProcess[]
  // Herdr: where each pane sits on the desktop.
  layout?: TabLayout
  // herdr-core: the tab of one terminal without herdr's labels (a helper a
  // pane started, or another program's). Named and closed, never split,
  // arranged or moved.
  unlabeled?: boolean
}

// A group's place in a Herdr worktree group: a linked worktree, or the
// repository's own checkout. branch is read in the background, so it can
// be missing for a moment. parent: a linked worktree's repository checkout,
// when open; the snapshot lists the worktree right after it.
export interface MuxGroupWorktree {
  linked: boolean
  branch?: string
  parent?: string
}

export interface MuxGroup {
  id: string
  name: string
  tabs: MuxTab[]
  worktree?: MuxGroupWorktree
  meta?: MuxMetaToken[]
  // herdr-core's group of other programs' terminals: no new tab, rename or
  // move; closing it closes the tabs it showed, one by one.
  other?: boolean
}

export interface MuxSnapshot {
  apiVersion: number
  backend: string
  // scroll: history is scrolled by the backend (scrollPane), not by the
  // xterm.js scrollback, which only ever holds screen renders (herdr).
  caps: {
    clientSideSelect: boolean
    copyMode: boolean
    scroll?: boolean
    // A program on the alternate screen that asked for mouse reports takes
    // scrollPane as wheel reports; the stream carries its own bytes, so
    // anything else scrolls the xterm.js scrollback (herdr-core).
    altScroll?: boolean
    // A pane's history and screen can be read as plain text (/panes/{id}/text);
    // not for a view-only client.
    paneText?: boolean
    // The client can take over the pane size (herdr's control mode).
    driveSize?: boolean
    // The agent routes (/agent/*) work: transcript, message, prompt.
    agentChat?: boolean
    // The files routes (/files/*) work: the backend reports a pane's directory.
    files?: boolean
    // The server takes image uploads (/uploads).
    uploads?: boolean
    // Under WSL: where Windows drives are mounted ("/mnt/") and the share
    // Windows names this distribution by, so the desktop app turns a
    // dropped file's path into the server's. Never to a view-only client.
    wslMounts?: string
    wslShare?: string
    // The server keeps deleted files for an Undo (files/delete, files/restore).
    trash?: boolean
    // Files offers folders besides the pane's (files/places): a full client.
    places?: boolean
    // Sign-in is on: the session can be ended (/logout).
    auth?: boolean
    // Groups (tmux sessions, Herdr workspaces) can be created, renamed and
    // closed (/groups).
    groups?: boolean
    // A group can be renamed, and takes a name at creation (not on
    // herdr-core, which names a new space after its folder); false on
    // herdr-core until herdr-app has laid the machine out.
    renameGroup?: boolean
    // A tab can be renamed (PATCH /tabs/{id}); false on herdr-core until
    // herdr-app has laid the machine out.
    renameTab?: boolean
    // The server sends Web Push when an agent needs the user (/push).
    push?: boolean
    // The server sends the alerts to an outside destination too
    // (/alerts/webhook); a client that may change it only.
    alertWebhook?: boolean
    // The server writes this device's UI debug measurements to its log
    // (/debug/ui): a native server, a client that may write.
    clientDebug?: boolean
    // Claude Code can be started in a pane that shows only its shell
    // (/agent/start): Herdr 0.8.2 or later.
    agentStart?: boolean
    // Git worktree workspaces can be listed, created, opened and removed
    // (/worktrees): Herdr 0.9.2 or later.
    worktrees?: boolean
    // Codex can be started too (it has a Chat view on this server's OS).
    agentStartCodex?: boolean
    // A start and a resume take a permission mode and the desktop app's
    // extra flags; an older server or machine ignores a mode.
    agentStartModes?: boolean
    // This client may pick a mode that loosens the agent's permissions
    agentStartLoosen?: boolean
    // A tab can be moved within its group (/tabs/{id}/move): Herdr 0.8.0
    // or later, tmux 3.2 or later, not psmux nor Herdr on Windows.
    reorderTabs?: boolean
    // A pane can be split, zoomed, swapped and resized (/panes/{id}/split,
    // zoom, swap, resize)
    paneLayout?: boolean
    // Zoom, swap and resize are offered too (paneLayout alone: split and
    // close): herdr-core only while Termote keeps its own layout. A server
    // that does not send it (an older one, on Machines) offers what
    // paneLayout says.
    paneArrange?: boolean
    // A pane can be named (PATCH /panes/{id}): tmux 3.0 or later, Herdr
    // 0.9.3 or later, Zellij 0.45.1 or later; never to a view-only client.
    renamePane?: boolean
    // The stream shows one pane, not its tab's layout (Herdr): zooming,
    // swapping and resizing would change only the desktop, so they are not
    // offered.
    paneStream?: boolean
    // A group can be moved (/groups/{id}/move): Herdr only.
    reorderGroups?: boolean
    // What this client may do: "view" changes nothing on the server (every
    // write is refused with 403 view_only). Absent without sign-in.
    role?: 'full' | 'view'
    // Devices can be paired, listed and revoked (/api/mux/devices*).
    devices?: boolean
    // The browsers signed in with the password can be listed and signed
    // out (/api/mux/signins*): sign-in is on.
    signins?: boolean
    // The prompt templates can be read, and changed by a full client
    // (/api/mux/templates*): the server's state dir holds them.
    templates?: boolean
    // The groups created last, with their directories, can be listed and
    // removed (/api/mux/recent-groups*): a full client, groups can be
    // created and the server's state dir keeps them.
    recentGroups?: boolean
    // A pane's package.json scripts, Makefile targets and the user's tasks
    // can be listed and run in a tab (/panes/{id}/tasks*): a full client.
    tasks?: boolean
    // The user's tasks can be listed and changed (/api/mux/tasks*).
    userTasks?: boolean
    // How the terminal backend is updated can be read
    // (GET /api/mux/mux-update), and with tasks its update run in a tab: a
    // full client.
    muxUpdate?: boolean
    // View-only role: the backend can stream a pane to it (tmux 3.2 or
    // later, Herdr); off, the stream is refused.
    viewStream?: boolean
    // This server reaches other machines (GET /api/mux/machines).
    machines?: boolean
    // An agent's proposal of PWA settings can be read
    // (GET /api/mux/settings/proposal); never through a machine.
    settingsProposals?: boolean
    // An .html file in Files can be previewed in a sandboxed frame
    // (GET files/html). Absent from an older server or machine.
    htmlPreview?: boolean
    // Each repository's worktree setup can be read (/api/mux/worktree-setup*),
    // and changed from a browser that may give a grant: a full client on a
    // backend with worktrees.
    worktreeSetup?: boolean
    // A machine's, read through this server: it takes a run's approval and
    // the dispatcher's settings from a browser signed in here. Absent from
    // an older machine, and always from this server's own caps.
    bridgeRuns?: boolean
    // The same for its schedules, their proposals and its pull request
    // triggers, a later release than bridgeRuns.
    bridgeSchedules?: boolean
  }
  groups: MuxGroup[]
  // The server's time when it answered (RFC 3339), for the client's clock
  // offset. Absent from an older server.
  serverNow?: string
  // Names this server (kept in its state dir): what the PWA keeps on the
  // device for a pane is stored under it. Absent from an older server.
  instanceId?: string
  // The machines this server reaches, with their status
  machines?: MachineInfo[]
  // An agent proposed PWA settings (termote settings propose): each device
  // reads them and the user applies them there
  settingsProposal?: SettingsProposalRef
  // An agent proposed a repository's worktree setup (termote worktree-setup
  // propose): full clients only, a machine's too
  worktreeSetupProposal?: SettingsProposalRef
  // LAN access is on in a network that is not trusted: full clients of this
  // server only (a machine's snapshot has none). Read with parseLanRef.
  lanNetwork?: unknown
}

export interface SettingsProposalRef {
  id: string
  expiresAt: string // RFC 3339, the server's clock
}

export interface SettingsProposal extends SettingsProposalRef {
  values: Record<string, unknown>
}

// The settings proposal of this server, whatever machine is open; null when
// there is none (it expired, or another replaced it and expired)
export async function fetchSettingsProposal(): Promise<SettingsProposal | null> {
  const res = await fetch(`${LOCAL_API}/settings/proposal`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (res.status === 404) return null
  if (!res.ok) throw await requestError(res)
  const body = (await res.json()) as Partial<SettingsProposal>
  if (
    typeof body.id !== 'string' ||
    typeof body.expiresAt !== 'string' ||
    !body.values ||
    typeof body.values !== 'object' ||
    Array.isArray(body.values)
  )
    return null
  return { id: body.id, expiresAt: body.expiresAt, values: body.values }
}

// A machine this server reaches over SSH: what GET /api/mux/machines lists.
// The server never names its host, user or key.
export type MachineStatus =
  | 'online'
  | 'offline'
  | 'connecting'
  | 'incompatible'
  | 'unauthorized'
  | 'hostkey'
  // Turned off by the user (termote machine disable): never connected to
  | 'disabled'

export interface MachinePane {
  id: string
  name?: string
  agent?: MuxAgent
}

export interface MachineInfo {
  id: string
  label: string
  status: MachineStatus
  // Its Termote release, while it is online (absent from an older server,
  // or a machine whose greeting named none)
  version?: string
  // Its last snapshot, cut down to names and agents (online machines only)
  groups?: Array<{
    id: string
    name: string
    tabs: Array<{ id: string; name: string; panes: MachinePane[] }>
  }>
}

export interface MachineList {
  machines: MachineInfo[]
  // This server's own, as in its snapshot: a page that shows a machine reads
  // that machine's snapshot instead
  lanNetwork?: LanNetworkRef
}

// The machines this server reaches; always this server's list, whatever
// machine is open.
export async function fetchMachines(): Promise<MachineList> {
  const res = await fetch(`${LOCAL_API}/machines`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = (await res.json()) as {
    machines?: MachineInfo[]
    lanNetwork?: unknown
  }
  return {
    machines: Array.isArray(body.machines) ? body.machines : [],
    lanNetwork: parseLanRef(body.lanNetwork),
  }
}

// The networks --lan is trusted on: always this server's, whatever machine
// is open (LOCAL_API). A change may close this page's own connection before
// the answer arrives: the call then rejects with anything but a
// RequestError.
const LAN_NETWORK = `${LOCAL_API}/lan-network`

// How long a change may take: to trust, the server waits for the router
export const LAN_CHANGE_TIMEOUT_MS = 20_000

// null when there is nothing to show: a server that predates it (404), LAN
// access off, or a system that does not show its networks. Blocking saved as
// on there is told all the same, as it has no effect.
export async function fetchLanNetwork(): Promise<LanNetworkView | null> {
  const res = await fetch(LAN_NETWORK, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (res.status === 501) return shownLanView(parseLanView(await res.json()))
  if (res.status === 404) return null
  if (!res.ok) throw await requestError(res, true)
  return parseLanView(await res.json())
}

async function changeLanNetwork(
  method: 'POST' | 'DELETE',
  url: string,
  body?: unknown,
): Promise<LanNetworkView> {
  const res = await fetch(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(LAN_CHANGE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return parseLanView(await res.json())
}

// Trusts the network id names (LanNetworkRef), if the machine is still on it
export const trustLanNetwork = (id: string) =>
  changeLanNetwork('POST', `${LAN_NETWORK}/trust`, { id })

// Whether other machines are refused on a network that is not trusted
export const blockUnknownLan = (enabled: boolean) =>
  changeLanNetwork('POST', `${LAN_NETWORK}/block`, { enabled })

// Stops trusting a saved network (TrustedLan)
export const forgetLanNetwork = (id: string) =>
  changeLanNetwork('DELETE', `${LAN_NETWORK}/trusted/${encodeURIComponent(id)}`)

// How long a retry may take: the server tries the machine at once, for up
// to 15 s
export const MACHINE_RETRY_TIMEOUT_MS = 20_000

// Tries a machine of this server again at once, without waiting out the
// backoff after its last failure; the status it reached
export async function retryMachine(id: string): Promise<string> {
  const res = await fetch(`${LOCAL_API}/machines/retry`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id }),
    signal: AbortSignal.timeout(MACHINE_RETRY_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = (await res.json()) as { status?: unknown }
  return typeof body.status === 'string' ? body.status : 'offline'
}

// State-changing calls always send JSON: the server rejects any other
// Content-Type on writes to block cross-site form posts.
async function write(
  method: 'POST' | 'PATCH' | 'DELETE',
  path: string,
  body?: unknown,
): Promise<{ ok?: boolean; id?: string; code?: string; error?: string }> {
  const res = await fetch(`${apiBase()}${path}`, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const data = await res.json()
  if (res.status === 403 && data?.code === 'view_only') reportViewOnly()
  return data
}

// A write the server refused because this device is view-only: the UI hides
// every way to write, so this only fires for one it missed, told once here
// instead of by each caller.
const viewOnlyRefusals = new EventTarget()

function reportViewOnly() {
  viewOnlyRefusals.dispatchEvent(new Event('refused'))
}

export function onViewOnlyRefusal(listener: () => void): () => void {
  viewOnlyRefusals.addEventListener('refused', listener)
  return () => viewOnlyRefusals.removeEventListener('refused', listener)
}

const tabPath = (id: string) => `/tabs/${encodeURIComponent(id)}`

// The session ended (24h, or a server restart) and the page was served by
// the service worker, so the server could not ask for credentials itself.
// An iOS home-screen app never shows the Basic auth prompt either: open the
// server's sign-in page, which comes back here once signed in.
export function signInUrl(): string {
  const { pathname, search, hash } = window.location
  // The pairing page is never a place to come back to: its code is spent.
  if (pathname === '/pair') return '/login'
  return `/login?next=${encodeURIComponent(pathname + search + hash)}`
}

async function readJSON<T>(
  res: Response,
  signIn: (url: string) => void,
): Promise<T> {
  if (res.status === 401) {
    clearBadge()
    signIn(signInUrl())
    throw new RequestError(401, 'unauthorized', 'sign-in required')
  }
  // A failed read ({"error": ...}) is no snapshot: reading it as one would
  // crash on the missing caps instead of reporting the server unreachable.
  if (!res.ok) throw await requestError(res)
  return res.json()
}

const openSignIn = (url: string) => window.location.assign(url)

// The snapshot is polled and the health read on load, so a session that
// ended is noticed within one poll.
export async function fetchSnapshot(signIn = openSignIn): Promise<MuxSnapshot> {
  return readJSON(
    await fetch(`${apiBase()}/snapshot`, {
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    }),
    signIn,
  )
}

// One status change of a pane's agent: from '' when it appeared, to ''
// when it went. The ids are the ones it had then (pane-remap moves them);
// key names the pane as paneKeys does.
export interface ActivityEvent {
  seq: number
  ts: string
  key: string
  groupId: string
  tabId: string
  paneId: string
  agent: string
  from: string
  to: string
}

// reset: the events start at the oldest the server keeps, not after the
// cursor (some were dropped, or the server restarted).
export interface ActivityPage {
  events: ActivityEvent[]
  latest: number
  oldest: number
  reset?: boolean
  serverNow: string
}

// The status changes since seq after (every kept one without it).
export async function fetchActivity(after?: number): Promise<ActivityPage> {
  const q = after === undefined ? '' : `?after=${after}`
  const res = await fetch(`${apiBase()}/activity${q}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// How full an agent's context is. contextWindow and contextPercent come
// from a server that knows the window; exact is false when it is assumed
// (Claude Code started without --model).
export interface OverviewUsage {
  contextTokens: number
  model?: string
  contextWindow?: number
  contextPercent?: number
  exact?: boolean
}

// One rate limit window of an account: the share used, its length and when
// it resets (RFC 3339). kind (session, weekly, monthly), model (a weekly
// window of one model) and label (a limit the provider names) come with the
// plan limits.
export interface UsageWindow {
  usedPercent: number
  windowMinutes: number
  resetsAt?: string
  kind?: 'session' | 'weekly' | 'monthly'
  model?: string
  label?: string
}

// Where an account's limits came from, and whether they could be read
export type AccountSource = 'transcript' | 'api' | 'statusline'
export type AccountState = 'ok' | 'expired' | 'unreadable' | 'unavailable'

// An account's rate limits: a Codex account's as its newest token_count row
// recorded them, or a Claude or Codex account's plan limits, at updatedAt.
// key groups the panes using it; it names no path. email: a full client's
// only.
export interface OverviewAccount {
  key: string
  agent: 'codex' | 'claude'
  plan?: string
  email?: string
  state?: AccountState
  source?: AccountSource
  windows: UsageWindow[]
  updatedAt?: string
}

// A directory of an agent's logins: the default one, or one a pane's agent
// runs with (waiting for its own confirm). name: its path, full client only.
export interface PlanLimitsDir {
  key: string
  agent: 'claude' | 'codex'
  name?: string
}

// A place a login is read from, for the consent dialog (full client only)
export interface PlanLimitsPlace {
  agent: 'claude' | 'codex'
  where: string
  fields: string
}

// GET /api/mux/plan-limits: what is on. full: this client may change it;
// browserOnly: it has full access, but turning things on takes a browser
// signed in with the password or a paired device (a server without sign-in):
// it turns them off only.
export interface PlanLimitsStatus {
  os: string
  full: boolean
  browserOnly?: boolean
  consent: {
    available: boolean
    enabled: boolean
    pendingDirs: PlanLimitsDir[]
    dirs: PlanLimitsDir[]
  }
  places?: PlanLimitsPlace[]
  statusline: {
    available: boolean
    reason?: 'native_only' | 'unstable_install' | 'unavailable'
    installed: PlanLimitsDir[]
    lastAt?: string
  }
}

export async function fetchPlanLimits(): Promise<PlanLimitsStatus> {
  const res = await fetch(`${apiBase()}/plan-limits`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// herdr-core's restore_screen (Settings, hc only): whether the core
// answering reads it, whether its config.toml reads, the value and the
// file's path (~ for home). A view-only device or another backend gets
// supported false.
export interface HcRestoreScreen {
  supported: boolean
  readable: boolean
  on: boolean
  path?: string
}

const hcRestoreScreenPath = '/hc/restore-screen'

export async function fetchHcRestoreScreen(): Promise<HcRestoreScreen> {
  const res = await fetch(`${apiBase()}${hcRestoreScreenPath}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// Writes the choice into herdr-core's config.toml; a refusal throws a
// RequestError with its code (errors.<code>).
export async function setHcRestoreScreen(
  on: boolean,
): Promise<HcRestoreScreen> {
  const res = await fetch(`${apiBase()}${hcRestoreScreenPath}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ on }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// herdr-core's layout source (Settings, hc only): who keeps the spaces, tabs
// and panes, Termote or herdr-app, the same for every client of the core.
// readable: the core's termote-layout is one Termote reads; changeable:
// this browser may change it (signed in, or a paired device). A view-only
// device or another backend gets supported false; source is absent when
// the core names one Termote does not know.
export type HcLayoutSourceName = 'termote' | 'herdr-app'

export interface HcLayoutSource {
  supported: boolean
  source?: HcLayoutSourceName
  readable: boolean
  changeable: boolean
}

const hcLayoutSourcePath = '/hc/layout-source'

export async function fetchHcLayoutSource(): Promise<HcLayoutSource> {
  const res = await fetch(`${apiBase()}${hcLayoutSourcePath}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// Sets the layout source; a refusal throws a RequestError with its code
// (errors.<code>).
export async function setHcLayoutSource(
  source: HcLayoutSourceName,
): Promise<HcLayoutSource> {
  const res = await fetch(`${apiBase()}${hcLayoutSourcePath}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ source }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// A plan limits write the server refused: its code, for errors.<code>
export class PlanLimitsError extends Error {
  constructor(readonly code: string) {
    super(code)
  }
}

async function planLimitsWrite<T>(path: string, body: unknown): Promise<T> {
  const data = (await write('POST', path, body)) as T & {
    code?: string
    error?: string
  }
  if (data.code || data.error)
    throw new PlanLimitsError(data.code ?? 'plan_limits_failed')
  return data
}

// Turns reading the logins on or off; dirs confirms waiting directories.
export function setPlanLimitsConsent(
  enabled: boolean,
  dirs: string[] = [],
): Promise<PlanLimitsStatus> {
  return planLimitsWrite('/plan-limits/consent', { enabled, dirs })
}

// One directory's outcome of turning the status line source on or off
export interface StatuslineResult {
  key: string
  name?: string
  outcome: 'installed' | 'restored' | 'changed' | 'missing' | (string & {})
}

export async function setPlanLimitsStatusline(
  enabled: boolean,
  dirs: string[] = [],
): Promise<StatuslineResult[]> {
  const r = await planLimitsWrite<{ results: StatuslineResult[] }>(
    '/plan-limits/statusline',
    { enabled, dirs },
  )
  return r.results
}

// Claude Code questions through its hook (Settings): whether it is on, in
// which Claude config dirs, and the panes' dirs not yet turned on. A dir's
// name (its path) only for a full client of this server.
export interface ClaudeHookState {
  available: boolean
  reason?: 'native_only' | 'unstable_install'
  full: boolean
  browserOnly?: boolean
  enabled: boolean
  dirs: PlanLimitsDir[]
  pendingDirs: PlanLimitsDir[]
}

export async function fetchClaudeHookState(): Promise<ClaudeHookState> {
  const res = await fetch(`${apiBase()}/claude-hook/state`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Turns the hook on (in the default dir and the pane dirs named) or off
// (in the dirs named, or all of them).
export function setClaudeHook(
  enabled: boolean,
  dirs: string[] = [],
): Promise<{ results: StatuslineResult[]; state: ClaudeHookState }> {
  return planLimitsWrite('/claude-hook/settings', { enabled, dirs })
}

// Reads every account's limits now; the next overview read shows them.
export async function refreshPlanLimits(): Promise<void> {
  await planLimitsWrite('/plan-limits/refresh', {})
}

// One overview card's data beyond the snapshot. lastTs: when the agent last
// wrote (server time). usage: how full its context is. accountKey: the
// Codex account it uses. unavailable: what could not be read this time
// ('transcript', 'changes', 'sessionUsage'), shown as pending.
// What a blocked agent's dialog waits for, in a few words. tool: the tool a
// permission names (Bash). text: its command or file, the question, or the
// folder to trust, on one line; a view-only device gets no command, file or
// folder.
export interface OverviewWaiting {
  kind: 'permission' | 'question' | 'trust' | 'held' | 'other'
  tool?: string
  text?: string
}

export interface OverviewPane {
  paneId: string
  key: string
  lastText?: string
  lastTs?: string
  branch?: string
  changed?: number
  changedTruncated?: boolean
  usage?: OverviewUsage
  // The session's tokens so far and their estimated cost, once the server
  // read them (in the background)
  sessionUsage?: SessionUsageTotals
  accountKey?: string
  unavailable?: string[]
  // The signed cursor of the conversation the card sums up, which its Stop
  // names
  cursor?: string
  // What a working Claude Code pane only waits for ("1 background agent"):
  // its turn is done, so the card shows no Stop
  background?: string
  // A blocked pane's; absent from an older server, and when its dialog
  // could not be read
  waiting?: OverviewWaiting
}

// A session's tokens and estimated cost (USD, absent when no model of it
// has a price), and its subagents' share. unpricedTokens: tokens of models
// without a price, left out of the cost. pricesUpdated: the price table's
// date (YYYY-MM-DD).
export interface SessionUsageTotals {
  tokens: number
  costUsd?: number
  unpricedTokens?: number
  subTokens?: number
  subCostUsd?: number
  pricesUpdated: string
}

export interface Overview {
  serverNow: string
  panes: OverviewPane[]
  accounts?: OverviewAccount[]
  // With limits: the agents whose accounts a provider is being asked for
  // now; their numbers come with a later read
  accountsLoading?: OverviewAccount['agent'][]
}

// Every agent's summary, in one read for all the overview's cards; with
// pane, that pane's alone and without its changes (the header's chip).
// limits: this browser shows plan limits, so the server may ask the
// providers when its kept numbers are due (never sent with plan limits off).
// accountsOnly: the accounts without the panes, which the server then reads
// far less often; one from before it ignores that and sends everything.
export async function fetchOverview(
  pane?: string,
  limits = false,
  accountsOnly = false,
): Promise<Overview> {
  const params = [
    ...(pane === undefined ? [] : [`pane=${encodeURIComponent(pane)}`]),
    ...(limits ? ['limits=1'] : []),
    ...(accountsOnly ? ['only=accounts'] : []),
  ]
  const q = params.length ? `?${params.join('&')}` : ''
  const res = await fetch(`${apiBase()}/overview${q}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// The machine running Termote (GET /api/mux/system). scope: whose numbers
// they are ('wsl': the WSL VM's, 'container': the container's). A value the
// OS does not give is null. Bytes are bytes; percents 0 to 100.
export type HostScope = 'host' | 'wsl' | 'container'

export interface HostMemory {
  total: number
  used: number
  percent: number
  // No exact source for the used figure (macOS, Windows swap)
  approx: boolean
  // A container's memory limit given as the total (absent before 2.17)
  limit?: boolean
}

export interface HostDisk {
  // 'home': the disk holding the home folder; 'windows': drive C: from WSL
  label: string
  total: number
  free: number
  percent: number
}

export interface HostBattery {
  percent: number
  charging: boolean
  plugged: boolean
  // To empty when discharging, to full when charging; null: no estimate
  minutesLeft: number | null
}

export interface HostPoint {
  t: string
  cpu: number | null
  mem: number | null
}

export interface HostStats {
  scope: HostScope
  cpu: { percent: number; count: number } | null
  // 1, 5 and 15 minutes; null on Windows
  load: number[] | null
  memory: HostMemory | null
  swap: HostMemory | null
  disks: HostDisk[] | null
  battery: HostBattery | null
  sampledAt: string
  // CPU and memory every 5 s for the last 15 minutes, oldest first
  history: HostPoint[]
}

export async function fetchHostStats(): Promise<HostStats> {
  const res = await fetch(`${apiBase()}/system`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// How long one machine has to say how loaded it is
export const GATE_TIMEOUT_MS = 5_000

// The load and the queue of `termote gate` on the machine behind base
// (GET /api/mux/gate). A view-only device gets the counts, no command.
export async function fetchGate(base: string): Promise<GateStatus> {
  const res = await fetch(`${base}/gate`, {
    signal: AbortSignal.timeout(GATE_TIMEOUT_MS),
  })
  // An error too may be another machine's: of any length, and never this
  // server's word that the device may only view
  const body = await readUpTo(res, GATE_MAX_BYTES)
  if (!res.ok)
    throw await requestError(new Response(body, { status: res.status }), true)
  return parseGate(JSON.parse(body))
}

// Both answer alike, and an answer may be another machine's (fetchGate)
async function gateSlotsAnswer(res: Response): Promise<GateSlots> {
  const body = await readUpTo(res, GATE_MAX_BYTES)
  if (!res.ok)
    throw await requestError(new Response(body, { status: res.status }), true)
  return parseGateSlots(JSON.parse(body))
}

// How many heavy commands run at once on the machine behind base, and what
// its history advises (GET /api/mux/gate/slots). Full access only.
export async function fetchGateSlots(base: string): Promise<GateSlots> {
  return gateSlotsAnswer(
    await fetch(`${base}/gate/slots`, {
      // It reads the settings and the history, each given a few seconds
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    }),
  )
}

// Sets that number, or goes back to the machine's default (null): a browser
// signed in with the password or as a paired device only. Throws
// RequestError (gate_slots_invalid, gate_settings_unreadable, run_user_only).
export async function saveGateSlots(
  base: string,
  slots: number | null,
): Promise<GateSlots> {
  return gateSlotsAnswer(
    await fetch(`${base}/gate/slots`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ slots }),
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    }),
  )
}

// One subagent of a Claude session. status is running until the transcript
// reports its end; stopped: killed, or stopped by the user; statusGuessed: done is a guess from how long its file
// has been quiet. depth is 1 for a subagent of the session itself.
export interface SubagentNode {
  id: string
  type: string
  description?: string
  status: 'running' | 'done' | 'stopped' | 'error'
  statusGuessed?: boolean
  startTs?: string
  endTs?: string
  lastTool?: string
  // The tokens of its last request: prompt and reply
  tokens?: number
  depth: number
  children: SubagentNode[]
}

// A background command of a Claude Code session: a shell (Bash), a Monitor
// or a Workflow. title: its description, else its command's first line,
// else the workflow's name (may be empty). An ended one has its status (as
// a subagent's) and, when its end was written with one, its endTs.
export interface BackgroundCommand {
  id: string
  title: string
  kind: 'shell' | 'monitor' | 'workflow'
  startTs?: string
  status?: 'done' | 'stopped' | 'error'
  endTs?: string
}

// truncated: more subagents (or deeper ones) than the server lists.
// commands: the session's background commands still running, oldest first;
// ended: the last ones to end, the last first.
export interface Subagents {
  nodes: SubagentNode[]
  truncated?: boolean
  commands?: BackgroundCommand[]
  ended?: BackgroundCommand[]
}

// The subagents of the pane's Claude session (none for another agent).
export async function fetchSubagents(paneId: string): Promise<Subagents> {
  const res = await fetch(
    `${apiBase()}/panes/${encodeURIComponent(paneId)}/agent/subagents`,
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// How the server was installed, which names the way to update it.
export type InstallKind =
  'release' | 'homebrew' | 'checkout' | 'container' | 'unknown'

export interface Health {
  apiVersion?: number
  // The server binary's version (absent before 1.14)
  version?: string
  install?: InstallKind
}

export async function fetchHealth(signIn = openSignIn): Promise<Health> {
  return readJSON(
    await fetch(`${LOCAL_API}/health`, {
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    }),
    signIn,
  )
}

// Reads the open machine's health through this server's proxy: its
// Termote's version and install, for Settings > About there. Never opens
// the sign-in page: a refused read is the machine's, not this browser's.
export async function fetchMachineHealth(): Promise<Health> {
  const res = await fetch(`${apiBase()}/health`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Ends this browser's session on the server and expires its cookie.
// Resolves to whether the server did.
export async function logout(): Promise<boolean> {
  const res = await fetch(`${LOCAL_API}/logout`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  return res.ok
}

// The server's Web Push key (caps.push): a subscription's
// applicationServerKey, base64url.
export async function getPushKey(): Promise<string> {
  const res = await fetch(`${LOCAL_API}/push/key`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return body.publicKey
}

async function pushWrite(
  method: 'POST' | 'DELETE',
  body: unknown,
  signal: AbortSignal,
): Promise<void> {
  const res = await fetch(`${LOCAL_API}/push/subscribe`, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal,
  })
  if (!res.ok) throw await requestError(res)
}

// Stores this device's subscription on the server (repeating it is no
// harm), with doneMode: which finished turns it hears of; left out, the
// server keeps the one it has. Throws RequestError when refused
// (invalid_endpoint, invalid_keys, invalid_done_mode, signed_out,
// push_unavailable).
export function subscribePush(
  sub: PushSubscriptionJSON,
  {
    doneMode,
    signal = AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  }: { doneMode?: NotifyDoneMode; signal?: AbortSignal } = {},
): Promise<void> {
  return pushWrite(
    'POST',
    { endpoint: sub.endpoint, keys: sub.keys, ...(doneMode && { doneMode }) },
    signal,
  )
}

// Removes this device's subscription from the server.
export function unsubscribePush(
  endpoint: string,
  signal = AbortSignal.timeout(REQUEST_TIMEOUT_MS),
): Promise<void> {
  return pushWrite('DELETE', { endpoint }, signal)
}

// The outside destination the server sends its alerts to too
// (/api/mux/alerts/webhook): never its URL or token, only their host.
export type AlertWebhookPreset =
  'ntfy' | 'slack' | 'discord' | 'telegram' | 'json'

export interface AlertWebhookEvents {
  blocked: boolean
  done: NotifyDoneMode
  jobReview: boolean
  jobCiFailed: boolean
  jobMerged: boolean
  jobPrReview: boolean
  // Termote stopped starting an approved job after failed starts
  jobDispatchFailed: boolean
  // A schedule's run did not start (missed while asleep or off, its
  // repository not open, or its job could not be made)
  scheduleMissed: boolean
}

export interface AlertWebhookView {
  configured: boolean
  preset?: AlertWebhookPreset
  // host/… of the URL; … for Telegram
  target?: string
  chatId?: string
  events: AlertWebhookEvents
  link: boolean
  // The links start with an address other devices can open
  reachableLink: boolean
  // The messages carry a link at all (none with link off, or when saved
  // only from the desktop app); an older server leaves it out
  hasLink?: boolean
  lang?: string
  lastSuccessAt?: string
  lastFailureAt?: string
  lastError?: string
}

export interface AlertWebhookInput {
  preset: AlertWebhookPreset
  // Left out (or empty): the server keeps the saved one for this preset
  url?: string
  token?: string
  chatId?: string
  events?: AlertWebhookEvents
  link?: boolean
  lang?: string
}

// Always this server's own (LOCAL_API): a machine's routes are never
// reached through it, and its destination is set on that machine.
const ALERT_WEBHOOK = `${LOCAL_API}/alerts/webhook`

async function alertWebhookRequest<T>(
  method: 'GET' | 'PUT' | 'DELETE' | 'POST',
  path: string,
  body?: unknown,
): Promise<T> {
  // Every write is JSON, a DELETE too: writeGuard refuses any other.
  const res = await fetch(path, {
    method,
    ...(method !== 'GET' && {
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body ?? {}),
    }),
    signal: AbortSignal.timeout(
      path.endsWith('/test') ? 20_000 : REQUEST_TIMEOUT_MS,
    ),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Throws RequestError (alerts_unavailable, view_only).
export function getAlertWebhook(): Promise<AlertWebhookView> {
  return alertWebhookRequest('GET', ALERT_WEBHOOK)
}

// Throws RequestError (invalid_webhook, alerts_unavailable).
export function saveAlertWebhook(
  input: AlertWebhookInput,
): Promise<AlertWebhookView> {
  return alertWebhookRequest('PUT', ALERT_WEBHOOK, input)
}

export async function removeAlertWebhook(): Promise<void> {
  await alertWebhookRequest('DELETE', ALERT_WEBHOOK)
}

// Sends the test message now. Throws RequestError (webhook_not_configured,
// webhook_failed).
export async function testAlertWebhook(): Promise<void> {
  await alertWebhookRequest('POST', `${ALERT_WEBHOOK}/test`, {})
}

export async function selectTab(id: string): Promise<boolean> {
  const data = await write('POST', `${tabPath(id)}/select`)
  return data.ok === true
}

// Resolves to the new tab's id, or null when the server refused. Zellij
// cannot lay out a tab in a session no client is attached to: that refusal
// throws RequestError 'no_client', whose message tells the user what to do.
export async function createTab(
  name?: string,
  groupId?: string,
): Promise<string | null> {
  const data = await write('POST', '/tabs', { groupId, name })
  if (data.code === 'no_client') {
    throw new RequestError(409, data.code, data.error ?? 'no client attached')
  }
  return data.ok === true ? (data.id ?? '') : null
}

// A close or rename of a tab: with its key, the server acts only while the
// id still names that tab, else throws RequestError 'changed' (409).
async function tabWrite(
  method: 'PATCH' | 'DELETE',
  path: string,
  body?: unknown,
): Promise<boolean> {
  const res = await fetch(`${apiBase()}${path}`, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 409) throw await requestError(res)
  const data = await res.json()
  return data.ok === true
}

export function closeTab(id: string, key?: string): Promise<boolean> {
  const query = key ? `?key=${encodeURIComponent(key)}` : ''
  return tabWrite('DELETE', tabPath(id) + query)
}

export function renameTab(
  id: string,
  name: string,
  key?: string,
): Promise<boolean> {
  return tabWrite('PATCH', tabPath(id), { name, key })
}

// A move answers within the server's 5 s wait for another move plus 5 s
// for its own: the client waits a little longer, so a move that worked is
// never reported as failed.
export const MOVE_REQUEST_TIMEOUT_MS = 15_000

// Moves a tab to position index (0-based) of its group and resolves to its
// id afterwards (a tmux id is a window index, which a move changes).
// Refusals throw RequestError (invalid_index, busy, unsupported, ...).
export async function moveTab(id: string, index: number): Promise<string> {
  const data = await groupWrite(
    'POST',
    `${tabPath(id)}/move`,
    { index },
    MOVE_REQUEST_TIMEOUT_MS,
  )
  return data.id ?? id
}

const groupPath = (id: string) => `/groups/${encodeURIComponent(id)}`

// A group (or move) write; a refusal throws RequestError with the server's code (empty
// when a guard in front of the route answered).
async function groupWrite(
  method: 'POST' | 'PATCH' | 'DELETE',
  path: string,
  body?: unknown,
  timeoutMs = REQUEST_TIMEOUT_MS,
): Promise<{
  id?: string
  alreadyOpen?: boolean
  // A worktree create's setup run and a remove's teardown run
  setup?: unknown
  teardown?: unknown
}> {
  const res = await fetch(`${apiBase()}${path}`, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(timeoutMs),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Opens a group (tmux session, Herdr workspace) starting in cwd (the host's
// home directory when empty) and returns its id.
export async function createGroup(name: string, cwd = ''): Promise<string> {
  const data = await groupWrite('POST', '/groups', { name, cwd })
  return data.id ?? ''
}

export async function renameGroup(id: string, name: string): Promise<void> {
  await groupWrite('PATCH', groupPath(id), { name })
}

// Ends the group and everything running in it.
export async function closeGroup(id: string): Promise<void> {
  await groupWrite('DELETE', groupPath(id))
}

// Moves a group to position index (0-based) among the groups that can move
// (not a Herdr linked worktree, which moves with its repository's).
export async function moveGroup(id: string, index: number): Promise<void> {
  await groupWrite(
    'POST',
    `${groupPath(id)}/move`,
    { index },
    MOVE_REQUEST_TIMEOUT_MS,
  )
}

// A group created with a directory, as the server recorded it: cwd is the
// directory as typed.
export interface RecentGroup {
  id: string
  name: string
  cwd: string
}

// The groups created last, newest first. readOnly: a newer Termote saved
// them, so none can be removed.
export async function listRecentGroups(): Promise<{
  groups: RecentGroup[]
  readOnly: boolean
}> {
  const res = await fetch(`${apiBase()}/recent-groups`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const data = await res.json()
  return { groups: data.groups ?? [], readOnly: data.readOnly === true }
}

// Removes one from the list on every device; a refusal throws RequestError
// (unknown_recent when another device removed it already).
export async function removeRecentGroup(id: string): Promise<void> {
  await groupWrite('DELETE', `/recent-groups/${encodeURIComponent(id)}`)
}

// A create or remove answers once git is done: the server waits up to 5s
// for another change, then 60s for git.
export const WORKTREE_REQUEST_TIMEOUT_MS = 75_000

// One checkout of a workspace's repository, its main one included.
// openable: a linked worktree on a branch, which Open worktree can open.
// groupId: the workspace showing it, when one does. path: none for a
// view-only device, which the server sends no worktree's folder.
export interface Worktree {
  path?: string
  branch?: string
  linked: boolean
  openable: boolean
  groupId?: string
  // No workspace shows it, and removeWorktree takes it with closed. Absent
  // from a server that cannot (an older one, a machine's say)
  removable?: boolean
  // The newest setup run in a linked worktree, its state only
  setup?: SetupRunRef
}

export interface WorktreeList {
  repoName: string
  worktrees: Worktree[]
  // Local branches, most recently committed first: bases of a new branch.
  branches: string[]
}

// The worktrees of the workspace's repository and its local branches.
export async function listWorktrees(groupId: string): Promise<WorktreeList> {
  const res = await fetch(
    `${apiBase()}/worktrees?groupId=${encodeURIComponent(groupId)}`,
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Above the server's own bound for the read (nestedReposTimeout)
export const NESTED_REPOS_TIMEOUT_MS = 20_000

// The git repositories of their own in the ignored folders of a worktree,
// which a remove deletes with it: some of their folders, and how many there
// are. cut: the server could not list them all, so there may be more.
export interface NestedRepos {
  repos: string[]
  total: number
  cut: boolean
}

// Reads them for the worktree groupId shows, or, with closed (a branch), for
// the one on it that no workspace shows, in groupId's repository. Throws on any failure, an answer
// of another shape and a server that does not know the route included: none
// found is only what a server said.
export async function listNestedRepos(
  groupId: string,
  closed?: string,
): Promise<NestedRepos> {
  const query = closed ? `?closed=${encodeURIComponent(closed)}` : ''
  const res = await fetch(
    `${apiBase()}/worktrees/${encodeURIComponent(groupId)}/nested-repos${query}`,
    { signal: AbortSignal.timeout(NESTED_REPOS_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  if (
    !Array.isArray(body?.repos) ||
    !body.repos.every((r: unknown) => typeof r === 'string') ||
    typeof body.total !== 'number' ||
    typeof body.cut !== 'boolean'
  ) {
    throw new Error('unexpected answer')
  }
  return {
    repos: body.repos,
    total: Math.max(body.total, body.repos.length),
    cut: body.cut,
  }
}

// A worktree change that ran out of time may still finish in Herdr: the
// client cannot tell, so it is reported as the server's unknown.
async function worktreeWrite(
  method: 'POST' | 'DELETE',
  path: string,
  body: unknown,
  timeoutMs: number,
) {
  try {
    return await groupWrite(method, path, body, timeoutMs)
  } catch (err) {
    const name = (err as Error)?.name
    if (name === 'TimeoutError' || name === 'AbortError') {
      throw new RequestError(0, 'unknown', 'no answer in time')
    }
    throw err
  }
}

// Checks out branch in a new worktree of the workspace's repository, made
// from base ('' for the current HEAD) when it is a new branch, and returns
// the new workspace's id, with the setup run it started when the repository
// has a worktree setup.
export async function createWorktree(w: {
  groupId: string
  branch: string
  base: string
  label: string
}): Promise<{ id: string; setup?: SetupRunStart }> {
  const data = await worktreeWrite(
    'POST',
    '/worktrees',
    w,
    WORKTREE_REQUEST_TIMEOUT_MS,
  )
  const setup = setupRunStart(data.setup)
  return setup ? { id: data.id ?? '', setup } : { id: data.id ?? '' }
}

// Opens the existing worktree of branch and returns its workspace's id.
export async function openWorktree(
  groupId: string,
  branch: string,
): Promise<string> {
  const data = await worktreeWrite(
    'POST',
    '/worktrees/open',
    { groupId, branch },
    REQUEST_TIMEOUT_MS,
  )
  return data.id ?? ''
}

// Deletes the worktree workspace groupId shows and closes it. path and
// branch are what the user confirmed: the server removes nothing else.
// closed: no workspace shows the worktree, and groupId is only one of its
// repository, which stays.
// teardownMs: how much longer the request may take for the repository's
// teardown, which runs first. Resolves to that teardown's run, when one ran.
export async function removeWorktree(
  groupId: string,
  w: { force: boolean; path: string; branch: string; closed?: boolean },
  teardownMs = 0,
): Promise<{ teardown?: SetupRunRef }> {
  const data = await worktreeWrite(
    'DELETE',
    `/worktrees/${encodeURIComponent(groupId)}`,
    {
      force: w.force,
      path: w.path,
      branch: w.branch,
      ...(w.closed ? { closed: true } : {}),
    },
    WORKTREE_REQUEST_TIMEOUT_MS + Math.max(0, teardownMs),
  )
  const teardown = setupRunRef(data.teardown)
  return teardown ? { teardown } : {}
}

// The worktree setup of a repository (/api/mux/worktree-setup*): files
// copied from the main checkout into a worktree Termote makes, symlinks made
// there, commands run there after it is made and before it is removed.
// Minutes for the timeouts, as the server keeps them.
export interface WorktreeSetupConfig {
  copy: string[]
  symlink: string[]
  setup: string[]
  teardown: string[]
  setupTimeout: number
  teardownTimeout: number
  // What must pass once a job's agent says it is done; both absent when the
  // server does not know a check (an older one, a machine's say)
  check?: string[]
  checkTimeout?: number
}

// A setup as the server answers it: its timeouts filled in, and when it was
// saved (sent back as read with a change)
export interface WorktreeSetupView extends WorktreeSetupConfig {
  updated: string
}

// running, then one of the others once it ended. ok with warnings: copied
// or linked items were refused (each named in the log); failed: a command
// exited with exit; interrupted: the server stopped during the run.
export type SetupRunState =
  'running' | 'ok' | 'failed' | 'timeout' | 'stopped' | 'interrupted'

// A run's state as a worktree or a job carries it: never its output
export interface SetupRunRef {
  runId: string
  state: SetupRunState
  exit?: number
  warnings?: number
  started?: string
  ended?: string
}

// The run a create or a rerun started
export interface SetupRunStart {
  runId: string
  state: SetupRunState
  hasCommands: boolean
  warnings: number
  timeoutSec?: number
}

// One run as GET /worktree-setup/runs/{id} answers it
export interface SetupRun extends SetupRunRef {
  kind: 'setup' | 'teardown' | 'check'
  worktree: string
  branch: string
  warnings: number
  hasCommands: boolean
  timeoutSec?: number
}

export interface SetupDefaults {
  setupTimeout: number
  teardownTimeout: number
  checkTimeout?: number
}

export interface WorktreeSetupInfo {
  repoName: string
  // null: the repository has no setup
  entry: WorktreeSetupView | null
  // A newer Termote saved the setups: they can be read, not changed
  readOnly: boolean
  // The PATH the setup's commands run with
  serverPath: string
  // Herdr's own worktree setup plugin: on, and the repository holds its
  // config (both would run); null off Herdr
  herdrPlugin: { enabled: boolean; repoConfig: boolean } | null
  // This browser may change it: signed in with the password or a full
  // paired device
  canGrant: boolean
  // checkTimeout: only from a server that keeps a check
  defaults: SetupDefaults
}

export type SetupField = keyof WorktreeSetupConfig

// What keeps a setup from being saved: index is the item's, -1 for the
// field as a whole; reason is the server's words
export interface SetupProblem {
  field: SetupField
  index: number
  reason: string
}

export interface WorktreeSetupProposal {
  id: string
  repoName: string
  entry: WorktreeSetupView
  // The setup it would replace, now; null when there is none
  current: WorktreeSetupView | null
  // The setup changed since the agent proposed: applying is refused
  stale: boolean
  expiresAt: string
  canGrant: boolean
}

const SETUP_RUN_STATES: readonly string[] = [
  'running',
  'ok',
  'failed',
  'timeout',
  'stopped',
  'interrupted',
]
const SETUP_FIELDS: readonly string[] = [
  'copy',
  'symlink',
  'setup',
  'teardown',
  'setupTimeout',
  'teardownTimeout',
  'check',
  'checkTimeout',
]

const isRecord = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)
const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((s): s is string => typeof s === 'string') : []
const count = (v: unknown): number | undefined =>
  typeof v === 'number' && Number.isFinite(v) ? v : undefined
const text = (v: unknown): string | undefined =>
  typeof v === 'string' ? v : undefined

// A run's state as sent, or null when it is not one: a machine's server may
// be another version
export function setupRunRef(v: unknown): SetupRunRef | null {
  if (
    !isRecord(v) ||
    typeof v.runId !== 'string' ||
    typeof v.state !== 'string' ||
    !SETUP_RUN_STATES.includes(v.state)
  )
    return null
  const ref: SetupRunRef = { runId: v.runId, state: v.state as SetupRunState }
  const exit = count(v.exit)
  const warnings = count(v.warnings)
  if (exit !== undefined) ref.exit = exit
  if (warnings !== undefined) ref.warnings = warnings
  if (text(v.started)) ref.started = text(v.started)
  if (text(v.ended)) ref.ended = text(v.ended)
  return ref
}

function setupRunStart(v: unknown): SetupRunStart | undefined {
  const ref = setupRunRef(v)
  if (!ref || !isRecord(v)) return undefined
  const start: SetupRunStart = {
    runId: ref.runId,
    state: ref.state,
    hasCommands: v.hasCommands === true,
    warnings: ref.warnings ?? 0,
  }
  const timeout = count(v.timeoutSec)
  if (timeout !== undefined) start.timeoutSec = timeout
  return start
}

// A setup as sent, every list a list of strings; null for none
export function setupView(v: unknown): WorktreeSetupView | null {
  if (!isRecord(v)) return null
  const checkTimeout = count(v.checkTimeout)
  return {
    copy: strings(v.copy),
    symlink: strings(v.symlink),
    setup: strings(v.setup),
    teardown: strings(v.teardown),
    setupTimeout: count(v.setupTimeout) ?? 0,
    teardownTimeout: count(v.teardownTimeout) ?? 0,
    ...(checkTimeout !== undefined && {
      check: strings(v.check),
      checkTimeout,
    }),
    updated: text(v.updated) ?? '',
  }
}

function setupProblems(v: unknown): SetupProblem[] | undefined {
  if (!Array.isArray(v)) return undefined
  return v.flatMap((p) =>
    isRecord(p) &&
    typeof p.field === 'string' &&
    SETUP_FIELDS.includes(p.field) &&
    typeof p.index === 'number'
      ? [
          {
            field: p.field as SetupField,
            index: p.index,
            reason: text(p.reason) ?? '',
          },
        ]
      : [],
  )
}

const setupPath = (rest = '') => `${apiBase()}/worktree-setup${rest}`
const proposalPath = (rest = '') => setupPath(`/proposal${rest}`)

async function setupRequest(
  url: string,
  method: string,
  body: unknown,
  timeoutMs = REQUEST_TIMEOUT_MS,
): Promise<Record<string, unknown>> {
  const res = await fetch(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(timeoutMs),
  })
  if (!res.ok) throw await requestError(res)
  const data: unknown = await res.json()
  return isRecord(data) ? data : {}
}

// The worktree setup of the workspace's repository, and what this browser
// may do with it. Throws RequestError (worktree_setup_unavailable, not_git,
// invalid_group_id, ...).
export async function getWorktreeSetup(
  groupId: string,
): Promise<WorktreeSetupInfo> {
  const res = await fetch(
    setupPath(`?groupId=${encodeURIComponent(groupId)}`),
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res, true)
  const body: unknown = await res.json()
  const b = isRecord(body) ? body : {}
  const herdr = isRecord(b.herdrPlugin) ? b.herdrPlugin : null
  const defaults = isRecord(b.defaults) ? b.defaults : {}
  const checkTimeout = count(defaults.checkTimeout)
  return {
    repoName: text(b.repoName) ?? '',
    entry: setupView(b.entry),
    readOnly: b.readOnly === true,
    serverPath: text(b.serverPath) ?? '',
    herdrPlugin: herdr
      ? {
          enabled: herdr.enabled === true,
          repoConfig: herdr.repoConfig === true,
        }
      : null,
    canGrant: b.canGrant === true,
    defaults: {
      setupTimeout: count(defaults.setupTimeout) ?? 10,
      teardownTimeout: count(defaults.teardownTimeout) ?? 5,
      ...(checkTimeout !== undefined && { checkTimeout }),
    },
  }
}

// Saves the repository's setup over the one read (updated: its updated, ''
// when there was none) and resolves to it as saved (null: it was empty, so
// removed). Throws RequestError: worktree_setup_conflict with current,
// invalid_worktree_setup with problems, worktree_setup_pwa_only, ...
export async function putWorktreeSetup(
  groupId: string,
  entry: WorktreeSetupConfig,
  updated: string,
): Promise<WorktreeSetupView | null> {
  const data = await setupRequest(setupPath(), 'PUT', {
    groupId,
    entry,
    updated,
  })
  return setupView(data.entry)
}

// Removes the repository's setup, the one read (updated). Throws
// RequestError as putWorktreeSetup.
export async function deleteWorktreeSetup(
  groupId: string,
  updated: string,
): Promise<void> {
  await setupRequest(setupPath(), 'DELETE', { groupId, updated })
}

// Names of the files git ignores in the main checkout (q: a part of the
// name), never their contents; truncated: there were more.
export async function suggestWorktreeSetup(
  groupId: string,
  q: string,
): Promise<{ files: string[]; truncated: boolean }> {
  const res = await fetch(
    setupPath(
      `/suggest?groupId=${encodeURIComponent(groupId)}&q=${encodeURIComponent(q)}`,
    ),
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res, true)
  const body: unknown = await res.json()
  const b = isRecord(body) ? body : {}
  return { files: strings(b.files), truncated: b.truncated === true }
}

// Runs the setup again in a linked worktree, named by its path and branch
// as the worktree list gave them: copies only what is missing, then the
// commands. Throws RequestError (setup_running, worktree_setup_none,
// not_found, changed, busy, worktree_setup_pwa_only).
export async function rerunWorktreeSetup(w: {
  groupId: string
  path: string
  branch: string
}): Promise<SetupRunStart> {
  const data = await setupRequest(
    setupPath('/rerun'),
    'POST',
    { groupId: w.groupId, path: w.path, branch: w.branch },
    WORKTREE_REQUEST_TIMEOUT_MS,
  )
  const run = setupRunStart(data.setup)
  if (!run) throw new Error('rerun reply without a run')
  return run
}

const runPath = (runId: string) =>
  setupPath(`/runs/${encodeURIComponent(runId)}`)

// A run's state now. Throws RequestError (not_found).
export async function getSetupRun(runId: string): Promise<SetupRun> {
  const res = await fetch(runPath(runId), {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body: unknown = await res.json()
  const ref = setupRunRef(body)
  if (!ref || !isRecord(body)) throw new Error('not a setup run')
  const run: SetupRun = {
    ...ref,
    kind:
      body.kind === 'teardown' || body.kind === 'check' ? body.kind : 'setup',
    worktree: text(body.worktree) ?? '',
    branch: text(body.branch) ?? '',
    warnings: ref.warnings ?? 0,
    hasCommands: body.hasCommands === true,
  }
  const timeout = count(body.timeoutSec)
  if (timeout !== undefined) run.timeoutSec = timeout
  return run
}

// A run's log, as plain text: shown as text, never as HTML.
export async function getSetupLog(runId: string): Promise<string> {
  const res = await fetch(`${runPath(runId)}/log`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.text()
}

// The agent's proposal of a worktree setup (the open machine's, when one
// is), with the setup it would replace; null when there is none.
export async function getWorktreeSetupProposal(): Promise<WorktreeSetupProposal | null> {
  const res = await fetch(proposalPath(), {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (res.status === 404) return null
  if (!res.ok) throw await requestError(res, true)
  const body: unknown = await res.json()
  if (!isRecord(body)) return null
  const entry = setupView(body.entry)
  if (
    typeof body.id !== 'string' ||
    typeof body.expiresAt !== 'string' ||
    !entry
  )
    return null
  return {
    id: body.id,
    repoName: text(body.repoName) ?? '',
    entry,
    current: setupView(body.current),
    stale: body.stale === true,
    expiresAt: body.expiresAt,
    canGrant: body.canGrant === true,
  }
}

// Saves the proposal as its repository's setup. Throws RequestError
// (proposal_gone, worktree_setup_conflict when the setup changed since the
// agent proposed, worktree_setup_pwa_only). A check goes with shown: the
// server applies none to a page that does not say it showed it.
export async function applyWorktreeSetupProposal({
  id,
  entry,
}: Pick<
  WorktreeSetupProposal,
  'id' | 'entry'
>): Promise<WorktreeSetupView | null> {
  const data = await setupRequest(proposalPath('/apply'), 'POST', {
    id,
    ...(entry.check && { shown: ['check'] }),
  })
  return setupView(data.entry)
}

// Drops proposal id on the server. Throws RequestError (proposal_gone,
// worktree_setup_pwa_only).
export async function dismissWorktreeSetupProposal(id: string): Promise<void> {
  await setupRequest(proposalPath(), 'DELETE', { id })
}

// Closes one pane of a split tab (herdr); the tab stays with its other panes.
export async function closePane(paneId: string): Promise<boolean> {
  const data = await write('DELETE', `/panes/${encodeURIComponent(paneId)}`)
  return data.ok === true
}

// Names a pane; '' clears its name. A refusal throws RequestError with the
// server's code: unknown_pane, invalid_name.
export async function renamePane(paneId: string, name: string): Promise<void> {
  await groupWrite('PATCH', `/panes/${encodeURIComponent(paneId)}`, { name })
}

// Pane layout. A refusal throws RequestError with the server's code:
// unknown_pane, unsupported, no_neighbor, busy, invalid_*.
export type SplitDirection = 'right' | 'down'
export type ZoomMode = 'toggle' | 'on' | 'off'
export type SwapDirection = 'prev' | 'next'
export type ResizeDirection = 'left' | 'right' | 'up' | 'down'

const panePath = (id: string) => `/panes/${encodeURIComponent(id)}`

// Opens a pane beside (right) or under (down) the pane, in cwd (the pane's
// own directory when empty), and resolves to its id.
export async function splitPane(
  paneId: string,
  direction: SplitDirection,
  cwd = '',
): Promise<string> {
  const data = await groupWrite(
    'POST',
    `${panePath(paneId)}/split`,
    cwd ? { direction, cwd } : { direction },
  )
  return data.id ?? ''
}

export async function zoomPane(paneId: string, mode: ZoomMode): Promise<void> {
  await groupWrite('POST', `${panePath(paneId)}/zoom`, { mode })
}

// Swaps the pane with the one before or after it in the pane strip.
export async function swapPane(
  paneId: string,
  direction: SwapDirection,
): Promise<void> {
  await groupWrite('POST', `${panePath(paneId)}/swap`, { direction })
}

// Moves the pane's edge amount cells (1-50) toward direction.
export async function resizePane(
  paneId: string,
  direction: ResizeDirection,
  amount: number,
): Promise<void> {
  await groupWrite('POST', `${panePath(paneId)}/resize`, { direction, amount })
}

export async function sendKeys(paneId: string, keys: string): Promise<boolean> {
  const data = await write(
    'POST',
    `/panes/${encodeURIComponent(paneId)}/keys`,
    { keys },
  )
  return data.ok === true
}

// What became of keys typed into a pane: typed; refused by the server
// before it typed anything (a 4xx: view-only, keys it does not take, no
// such pane); or unknown, with no answer that says (a network error, a 5xx:
// a backend that timed out may have queued them all the same)
export type KeysOutcome = 'typed' | 'refused' | 'unknown'

// sendKeys, telling a refusal from an outcome nobody knows
export async function typeKeys(
  paneId: string,
  keys: string,
  signal?: AbortSignal,
): Promise<KeysOutcome> {
  let res: Response
  try {
    res = await fetch(`${apiBase()}/panes/${encodeURIComponent(paneId)}/keys`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ keys }),
      signal,
    })
  } catch {
    return 'unknown'
  }
  if (res.ok) return 'typed'
  if (res.status >= 500) return 'unknown'
  // Told once if this device is view-only
  await requestError(res)
  return 'refused'
}

// Most rows one scrollPane call may move; the server rejects more.
export const MAX_SCROLL_LINES = 10000

// Moves the pane's view lines rows back into its history (negative: toward
// the live screen).
export async function scrollPane(
  paneId: string,
  lines: number,
): Promise<boolean> {
  const data = await write(
    'POST',
    `/panes/${encodeURIComponent(paneId)}/scroll`,
    { lines },
  )
  return data.ok === true
}

// Default and largest history a pane text read asks for (server/mux_pane_text.go)
export const PANE_TEXT_LINES = 1000
export const PANE_TEXT_MAX_LINES = 5000

export interface PaneText {
  text: string
  lines: number
  // The oldest lines were cut at the server's size limit
  truncated: boolean
  // The pane holds history past what was read
  more?: boolean
  // Where the cursor is (tmux only; left out when it could not be read):
  // its cell on the screen, and whether it sits past the last character of
  // the text's last line with nothing after it
  cursor?: { col: number; row: number; atEnd: boolean }
}

// A pane's plain text: lines rows of history and its screen
export async function fetchPaneText(
  paneId: string,
  lines: number,
  signal?: AbortSignal,
): Promise<PaneText> {
  const res = await fetch(
    `${apiBase()}/panes/${encodeURIComponent(paneId)}/text?lines=${lines}`,
    { signal },
  )
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

export async function fetchTerminalToken(): Promise<string> {
  const attempts = 3
  const delay = (ms: number) => new Promise((r) => setTimeout(r, ms))

  for (let i = 0; i < attempts; i++) {
    const ctrl = new AbortController()
    /* v8 ignore next */
    const timeout = setTimeout(() => ctrl.abort(), 5000)
    try {
      const res = await fetch(`${apiBase()}/stream-token`, {
        signal: ctrl.signal,
      })
      clearTimeout(timeout)
      const isRetryable =
        [502, 503, 504].includes(res.status) && i < attempts - 1
      if (isRetryable) {
        await delay(1000 * (i + 1))
        continue
      }
      if (!res.ok) throw new Error(`Token request failed: ${res.status}`)
      const data = await res.json()
      return data.token
    } catch (err) {
      clearTimeout(timeout)
      if (i < attempts - 1) {
        await delay(1000 * (i + 1))
        continue
      }
      throw err
    }
  }
  throw new Error('Token request failed after retries')
}

// Agent chat (/api/mux/panes/{id}/agent/*). Shapes match server/agent.go.

export interface TranscriptPart {
  kind: 'text' | 'thinking' | 'tool' | 'image'
  text?: string
  tool?: string
  toolId?: string
  // One-line summary of the tool input (a path, a command)
  input?: string
  result?: string
  isError?: boolean
  // The user declined the call in the agent's dialog: not an error
  declined?: boolean
  // What the user answered a question tool (Claude Code's AskUserQuestion)
  answers?: ToolAnswer[]
  // A tool result whose call is not in this read; attached by toolId when
  // the call is known.
  orphan?: boolean
  clipped?: boolean
  // What a tool call's card shows beyond the one-line input
  detail?: ToolDetail
  // The claude.ai Artifact a call published, from its result
  artifact?: ArtifactRef
  // An image part's signed reference for agentImageUrl; absent when the
  // server cannot serve the image (another agent, an older server)
  image?: string
}

export interface ArtifactRef {
  url: string
  action: 'created' | 'updated'
  // The version it is now at; absent when the result gave none
  version?: number
}

export interface ToolQuestion {
  header?: string
  question: string
  multiSelect?: boolean
  options?: { label: string; description?: string }[]
}

// The user's answer to one question, by the question's text; several
// options picked are one answer, joined by ", "
export interface ToolAnswer {
  question: string
  answer: string
}

export interface ToolDetail {
  // The description the model gave the call
  description?: string
  // A command whole (Bash, a Codex command)
  command?: string
  // Replacements of an edit; a new file (Write) has only new
  edits?: { old?: string; new?: string }[]
  // What a question tool (Claude Code's AskUserQuestion) asked
  questions?: ToolQuestion[]
  clipped?: boolean
  // The edits of a sensitive file were left out
  hidden?: boolean
}

export interface TranscriptEntry {
  id: string
  ts?: string
  role: 'user' | 'assistant' | 'summary' | 'note'
  parts: TranscriptPart[]
}

export interface TranscriptPage {
  agent: string
  sessionId: string
  status: string
  entries: TranscriptEntry[]
  // Continues a forward read; empty on a reply to a before read
  cursor: string
  // Reads the entries older than this page; absent at the start
  before?: string
  // The entries replace everything held
  reset: boolean
}

// What a refused request carries besides its code, by route
export interface RequestErrorDetails {
  limit?: number
  // prompt_changed: the dialog now on screen (null when none)
  prompt?: AgentPrompt | null
  // files 409: the pane's root now
  root?: string
  // message 400: the attached upload ids the server no longer has
  images?: string[]
  // files/create 409 exists: the name taken, as the server cleaned it
  path?: string
  // files/delete 409 changed: a swapped file that stayed in the trash
  trashId?: string
  // templates 409 conflict: the template as another device saved it
  template?: PromptTemplate
  // templates import 400: the template the error is about
  index?: number
  // templates 400 invalid_template, tasks 400 invalid_task: what is wrong
  field?: 'name' | 'text' | 'command'
  // files/document 413 too_large: the file's size in bytes
  size?: number
  // tasks 409 conflict: the task as another device saved it
  task?: UserTask
  // jobs 409 job_conflict: the job as it is now (without its live state)
  job?: Job
  // tasks/run 409 task_running: the run still running, and its tab
  runId?: string
  tabId?: string
  // agent/resume 409 session_live: the pane running the session
  paneId?: string
  // files/content 422 unencodable: the line (1-based) and the character the
  // file's encoding cannot hold
  line?: number
  char?: string
  // files/content 422 not_editable: why the file cannot be saved
  reason?: string
  // worktree-setup 409 worktree_setup_conflict: the setup as it is now
  // (null when there is none now)
  current?: WorktreeSetupView | null
  // worktree-setup 400 invalid_worktree_setup: what is wrong
  problems?: SetupProblem[]
  // agent/message 409 input_has_draft: the text the terminal's box holds
  draft?: string
  // dispatch 409 dispatch_changed: the settings as they are now
  settings?: DispatchSettings
  // asks/{id}/answer 409 review_files_changed: the files of the review
  // that changed since it was asked
  files?: string[]
  // jobs/runs/approve 409 runs_refused: each job that cannot be approved
  // as it is, with its code; none of the request was
  refused?: JobRefusal[]
}

// A refused request: the HTTP status and the server's stable code.
export class RequestError extends Error implements RequestErrorDetails {
  readonly limit?: number
  readonly prompt?: AgentPrompt | null
  readonly root?: string
  readonly images?: string[]
  readonly path?: string
  readonly trashId?: string
  readonly template?: PromptTemplate
  readonly index?: number
  readonly field?: 'name' | 'text' | 'command'
  readonly size?: number
  readonly task?: UserTask
  readonly job?: Job
  readonly runId?: string
  readonly tabId?: string
  readonly paneId?: string
  readonly line?: number
  readonly char?: string
  readonly reason?: string
  readonly current?: WorktreeSetupView | null
  readonly problems?: SetupProblem[]
  readonly draft?: string
  readonly settings?: DispatchSettings
  readonly files?: string[]
  readonly refused?: JobRefusal[]

  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    details: RequestErrorDetails = {},
  ) {
    super(message)
    Object.assign(this, details)
  }
}

// The agent routes' name for it, kept for their callers
export { RequestError as AgentRequestError }

// read: a refusal of a read, which its view tells in place (a view-only
// device reads files in a git repository only), never in the toast that a
// poll would repeat.
export async function requestError(
  res: Response,
  read = false,
): Promise<RequestError> {
  const body = await res.json().catch(() => ({}))
  if (!read && res.status === 403 && body.code === 'view_only') {
    reportViewOnly()
  }
  return new RequestError(
    res.status,
    body.code ?? '',
    body.error ?? `request failed: ${res.status}`,
    {
      limit: body.limit,
      prompt: body.prompt,
      root: body.root,
      images: body.images,
      path: body.path,
      trashId: body.trashId,
      template: body.template,
      index: body.index,
      size: typeof body.size === 'number' ? body.size : undefined,
      field: body.field,
      task: body.task,
      job: isJob(body.job) ? body.job : undefined,
      runId: body.runId,
      tabId: body.tabId,
      paneId: typeof body.paneId === 'string' ? body.paneId : undefined,
      line: typeof body.line === 'number' ? body.line : undefined,
      char: typeof body.char === 'string' ? body.char : undefined,
      reason: typeof body.reason === 'string' ? body.reason : undefined,
      current:
        body.code === 'worktree_setup_conflict'
          ? setupView(body.current)
          : undefined,
      problems: setupProblems(body.problems),
      draft: typeof body.draft === 'string' ? body.draft : undefined,
      settings: body.code === 'dispatch_changed' ? body.settings : undefined,
      files: Array.isArray(body.files)
        ? body.files.filter((f: unknown) => typeof f === 'string')
        : undefined,
      refused:
        body.code === 'runs_refused' && Array.isArray(body.jobs)
          ? body.jobs.filter(isJobRefusal)
          : undefined,
    },
  )
}

const agentPath = (paneId: string, op: string) =>
  `${apiBase()}/panes/${encodeURIComponent(paneId)}/agent/${op}`

// An image of the pane's agent transcript, by the reference its part carries
export const agentImageUrl = (paneId: string, src: string) =>
  `${agentPath(paneId, 'image')}?src=${encodeURIComponent(src)}`

export async function fetchTranscript(
  paneId: string,
  query: { cursor?: string; before?: string } = {},
): Promise<TranscriptPage> {
  const params = new URLSearchParams()
  if (query.cursor) params.set('cursor', query.cursor)
  if (query.before) params.set('before', query.before)
  const qs = params.toString()
  const res = await fetch(
    agentPath(paneId, 'transcript') + (qs ? `?${qs}` : ''),
  )
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// The conversation of one subagent of the pane's Claude Code session, read
// like the session's own (cursor forward, before for older entries). Its
// errors keep their code: session_not_found is a subagent with no file, a
// 404 without one a server too old to have the route (a machine).
export async function fetchSubagentTranscript(
  paneId: string,
  agentId: string,
  query: { cursor?: string; before?: string } = {},
): Promise<TranscriptPage> {
  const params = new URLSearchParams()
  if (query.cursor) params.set('cursor', query.cursor)
  if (query.before) params.set('before', query.before)
  const qs = params.toString()
  const res = await fetch(
    agentPath(paneId, `subagents/${encodeURIComponent(agentId)}/transcript`) +
      (qs ? `?${qs}` : ''),
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// A Claude Code, Codex or OpenCode session that ran in the pane's root or
// under it, as the history lists it.
export type HistoryAgent = 'claude' | 'codex' | 'opencode'

export interface HistorySession {
  agent: HistoryAgent
  id: string
  title: string
  // custom: the user named it; ai: the agent did; prompt: its first prompt
  titleSource: 'custom' | 'ai' | 'prompt'
  // The session's directory under the pane's root, '' at the root
  cwd: string
  branch?: string
  updatedAt: string
  // The pane running it now
  live?: { tabId: string; paneId: string }
  // The model of its last answer (OpenCode's sessions only)
  model?: string
}

export interface HistoryPage {
  sessions: HistorySession[]
  // Continues the listing; absent at its end
  next?: string
  // Codex's rollouts past the newest 2000 were not read
  truncated: boolean
  // The agents with a session in the root, whichever one the page is for;
  // absent from a server older than this field
  agents?: HistoryAgent[]
}

// A page of the pane's session history, newest first.
export async function fetchAgentHistory(
  paneId: string,
  query: { agent?: HistoryAgent; cursor?: string } = {},
): Promise<HistoryPage> {
  const params = new URLSearchParams()
  if (query.agent) params.set('agent', query.agent)
  if (query.cursor) params.set('cursor', query.cursor)
  const qs = params.toString()
  const res = await fetch(agentPath(paneId, 'history') + (qs ? `?${qs}` : ''), {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// An excerpt of a message found in an old session
export interface HistoryHit {
  // The message's entry in the transcript
  id: string
  role: 'user' | 'assistant'
  ts?: string
  text: string
  // The matches in text, in UTF-16 units
  ranges: [number, number][]
  // Reads the transcript up to some entries after the message (its before);
  // absent when the end of the transcript shows it
  open?: string
}

export interface HistoryFound extends HistorySession {
  // Messages that match: 0 when only the title or the branch does
  matches: number
  // The newest of them
  hits: HistoryHit[]
}

export interface HistorySearchPage {
  sessions: HistoryFound[]
  // Sessions this reply went through
  searched: number
  // Goes on with the older sessions; absent when none are left
  next?: string
  truncated: boolean
  // The agents whose sessions are searched by title only
  titlesOnly?: HistoryAgent[]
}

// Sessions of the pane's history whose title, branch or words hold q, newest
// first: those the server got through in a few seconds. For a full device.
export async function searchAgentHistory(
  paneId: string,
  query: { q: string; agent?: HistoryAgent; cursor?: string },
  signal: AbortSignal,
): Promise<HistorySearchPage> {
  const params = new URLSearchParams({ q: query.q })
  if (query.agent) params.set('agent', query.agent)
  if (query.cursor) params.set('cursor', query.cursor)
  const res = await fetch(`${agentPath(paneId, 'history/search')}?${params}`, {
    signal,
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// The transcript of a session of the history: its end, or the entries older
// than before.
export async function fetchHistoryTranscript(
  paneId: string,
  agent: HistoryAgent,
  sessionId: string,
  before?: string,
): Promise<TranscriptPage> {
  const params = new URLSearchParams({ agent })
  if (before) params.set('before', before)
  const res = await fetch(
    `${agentPath(paneId, `history/${encodeURIComponent(sessionId)}/transcript`)}?${params}`,
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// A total and its estimated cost (USD; absent when none of its tokens has a
// price), with the tokens of models without one.
export interface UsagePart {
  tokens: number
  costUsd?: number
  unpricedTokens?: number
}

// One session's usage (GET .../agent/usage): every token by kind, by model,
// and its subagents' share.
export interface SessionUsage extends Omit<UsagePart, 'tokens'> {
  tokens: {
    input: number
    cacheRead: number
    cacheWrite: number
    output: number
    reasoning: number
    total: number
  }
  unpricedModels?: string[]
  models: { id: string; tokens: number; costUsd?: number }[]
  sub?: UsagePart
  pricesUpdated: string
}

// One agent's 15 minutes (t: its start, UTC)
export interface UsageBucket extends UsagePart {
  t: string
  agent: HistoryAgent
}

// The usage of the last 8 days by 15 minutes, oldest first, for a device to
// fold into its own days. truncated: not every file was read.
export interface UsageSummary {
  buckets: UsageBucket[]
  since: string
  truncated: boolean
  pricesUpdated: string
}

// The tokens of a session of the pane's history. (The session the pane runs
// has its totals on its overview card.)
export async function fetchSessionUsage(
  paneId: string,
  session: { agent: HistoryAgent; id: string },
): Promise<SessionUsage> {
  const qs = new URLSearchParams({ agent: session.agent, session: session.id })
  const res = await fetch(`${agentPath(paneId, 'usage')}?${qs}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// A file a session changed through its tool calls, relative to the pane's
// root. For a view-only device only path and sensitive: when, how often and
// by whom are not sent. ops: what was done (a set); running: a call is
// waiting for its result; sub: only subagents changed it; deleted: its
// latest change deleted it (or moved it away).
export type TouchedOp = 'edit' | 'write' | 'delete' | 'move'
export interface TouchedFile {
  path: string
  ops?: TouchedOp[]
  count?: number
  lastAt?: string
  sub?: boolean
  running?: boolean
  deleted?: boolean
  sensitive: boolean
}

// skipped: files outside the folder or never shown, only counted;
// truncated: only the latest 2000 were read.
export interface TouchedFiles {
  files: TouchedFile[]
  skipped: number
  truncated: boolean
}

// The files the pane's running session changed, or with session one of its
// history's.
export async function fetchTouchedFiles(
  paneId: string,
  session?: { agent: HistoryAgent; id: string },
  signal?: AbortSignal,
): Promise<TouchedFiles> {
  const qs = session
    ? `?${new URLSearchParams({ agent: session.agent, session: session.id })}`
    : ''
  const res = await fetch(`${agentPath(paneId, 'touched')}${qs}`, {
    signal: signal ?? AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// The usage of every session of the pane's folder, or of every session of
// the server's user (no pane).
export async function fetchUsageSummary(
  paneId?: string,
): Promise<UsageSummary> {
  const url =
    paneId === undefined
      ? `${apiBase()}/usage`
      : agentPath(paneId, 'usage/summary')
  const res = await fetch(url, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// Where a session resumes: a new tab of the pane's group, or the pane's own
// idle shell.
export type ResumeWhere = 'tab' | 'here'

// A resume waits for a new tab's shell (up to 15 s), then types: above the
// server's own bound for that work.
export const RESUME_REQUEST_TIMEOUT_MS = 45_000

// Resumes a session of the history (fork: as a new Claude Code session).
// Resolves to the tab and pane it runs in. Throws RequestError: code
// session_live with tabId and paneId when it runs in a pane already.
export async function resumeAgentSession(
  paneId: string,
  body: {
    agent: HistoryAgent
    session: string
    where: ResumeWhere
    fork?: boolean
    // A permission mode, as a start takes it
    mode?: string
  },
): Promise<{ tabId: string; paneId: string; modeApplied?: boolean }> {
  const res = await fetch(agentPath(paneId, 'resume'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(RESUME_REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Sends text, after the uploaded images (ids from /uploads), to the agent as
// one message. Throws AgentRequestError when the server refuses (the screen
// is not an empty input box, the session changed, an image is gone).
// Resolves queued: the agent was working and took the message into its own
// queue (202), to read when it is ready.
export async function sendAgentMessage(
  paneId: string,
  text: string,
  cursor: string,
  images: string[] = [],
  // Where each image goes in text: a UTF-8 byte offset (none: before it)
  at: number[] = [],
  // Clear a draft typed in the terminal's input box first (the user chose
  // to, after input_has_draft); the server does it only for an idle agent.
  replaceDraft = false,
): Promise<{ queued: boolean }> {
  const res = await fetch(agentPath(paneId, 'message'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      text,
      cursor,
      ...(images.length > 0 && { images, at }),
      ...(replaceDraft && { replaceDraft }),
    }),
  })
  if (!res.ok) throw await requestError(res)
  return { queued: res.status === 202 }
}

// Submits the draft the terminal's input box holds, as Enter there: the
// "Send it" of an input_has_draft refusal. draft is the text that refusal
// showed; the server sends nothing when the box holds anything else
// (draft_changed), the agent works or a dialog is open (input_not_ready).
export async function submitAgentDraft(
  paneId: string,
  cursor: string,
  draft: string,
): Promise<void> {
  const res = await fetch(agentPath(paneId, 'submit-draft'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ cursor, draft }),
  })
  if (!res.ok) throw await requestError(res)
}

// Ends the turn the agent in a pane is running, as Esc in its terminal,
// only in the session cursor names (the conversation shown) and only while
// it works with no dialog open. Throws AgentRequestError when the server
// refuses (agent_not_working, agent_no_turn, agent_blocked,
// interrupt_pending, session_changed); it answers once the key is sent, not once the agent
// stopped.
export async function interruptAgent(
  paneId: string,
  cursor: string,
): Promise<void> {
  const res = await fetch(agentPath(paneId, 'interrupt'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ cursor }),
  })
  if (!res.ok) throw await requestError(res)
}

// The agents a pane can start, with the arguments the server picks.
export type StartAgentKind = 'claude' | 'codex' | 'opencode'

// How a start goes: starting until the agent is ready for a message, asks
// something first (blocked), ends (exited) or never gets ready (timeout).
export type AgentStartState =
  'starting' | 'ready' | 'blocked' | 'exited' | 'timeout'

// A start may wait for a shell and make several Herdr calls (about 22 s at
// worst on the server): waited for longer than a read.
export const START_REQUEST_TIMEOUT_MS = 30_000

// What a start takes besides its kind: the first message, a permission
// mode (utils/agent-modes.ts; left out: default), and noExtraFlags to start
// without the desktop app's extra flags.
export interface StartRequestOptions {
  prompt?: string
  mode?: string
  noExtraFlags?: boolean
}

// Asks the server to start kind in the pane's shell, with prompt as its
// first message when given (never typed: the server hands it over from a
// file). Resolves once the command is typed, not once the agent is ready
// (agentStartState); prompt tells whether the server took the prompt (an
// older one starts the agent without it), mode the mode it started in ("":
// an older server, which ignores one), extraFlags how many extra flags it
// added. Throws RequestError when refused (pane_busy, starting, unsupported,
// prompt_unsupported_shell, invalid_mode, mode_refused, ...).
export async function startAgent(
  paneId: string,
  kind: StartAgentKind,
  opts: StartRequestOptions = {},
): Promise<{ prompt: boolean; mode: string; extraFlags: number }> {
  const { prompt, mode, noExtraFlags } = opts
  const res = await fetch(agentPath(paneId, 'start'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      kind,
      ...(prompt && { prompt }),
      ...(mode && mode !== 'default' && { mode }),
      ...(noExtraFlags && { noExtraFlags }),
    }),
    signal: AbortSignal.timeout(START_REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json().catch(() => ({}))
  return {
    prompt: !!prompt && body?.prompt === true,
    mode: typeof body?.mode === 'string' ? body.mode : '',
    extraFlags: typeof body?.extraFlags === 'number' ? body.extraFlags : 0,
  }
}

// One agent's extra flags as GET agent-start-flags gives them: the tokens
// and their version only to a signed-in browser or the desktop app.
export interface AgentStartFlags {
  flags?: string[]
  version?: number
  count: number
}

export interface AgentStartFlagsView {
  kinds: Partial<Record<StartAgentKind, AgentStartFlags>>
  // This client may change them (the desktop app)
  editable: boolean
}

// Reads this server's flags, or with current the machine open's (the one a
// start from the Chat runs on).
export async function fetchAgentStartFlags(
  current = false,
): Promise<AgentStartFlagsView> {
  const base = current ? apiBase() : LOCAL_API
  const res = await fetch(`${base}/agent-start-flags`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  // A machine's answer is another computer's: kept to what it should hold
  const body: unknown = await res.json()
  if (!isRecord(body) || !isRecord(body.kinds))
    throw new RequestError(res.status, '', 'not a list of flags')
  const kinds: AgentStartFlagsView['kinds'] = {}
  for (const [kind, v] of Object.entries(body.kinds)) {
    if (!isRecord(v)) continue
    kinds[kind as StartAgentKind] = {
      ...(v as Partial<AgentStartFlags>),
      count: typeof v.count === 'number' ? v.count : 0,
    }
  }
  return { kinds, editable: body.editable === true }
}

// Saves kind's whole list, read at version. Throws RequestError:
// invalid_flag with index, flags_conflict, flags_unreadable.
export async function saveAgentStartFlags(
  kind: StartAgentKind,
  flags: string[],
  version: number,
): Promise<{ version: number }> {
  const res = await fetch(`${LOCAL_API}/agent-start-flags`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind, flags, version }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const saved = await res.json()
  // A start composer open meanwhile counts them again
  window.dispatchEvent(new Event(AGENT_START_FLAGS_EVENT))
  return saved
}

// The mode Claude Code takes on the machine open when `termote agents start`
// names none (server/cli_start_mode_routes.go).
export async function fetchCliStartMode(): Promise<string> {
  const res = await fetch(`${apiBase()}/cli-start-mode`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body: unknown = await res.json()
  if (
    !isRecord(body) ||
    !isRecord(body.modes) ||
    typeof body.modes.claude !== 'string'
  )
    throw new RequestError(res.status, '', 'not a start mode')
  return body.modes.claude
}

// Saves it. Throws RequestError: mode_refused for a mode that loosens from a
// client that may not pick one, start_mode_unreadable.
export async function saveCliStartMode(mode: string): Promise<string> {
  const res = await fetch(`${apiBase()}/cli-start-mode`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind: 'claude', mode }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return mode
}

// Sent on window once a save of the extra flags succeeded
export const AGENT_START_FLAGS_EVENT = 'termote-agent-start-flags'

// The state of this server's latest start in the pane. Throws RequestError
// no_start (404) when there is none.
export async function agentStartState(
  paneId: string,
): Promise<{ kind: StartAgentKind; state: AgentStartState }> {
  const res = await fetch(agentPath(paneId, 'start'), {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// A dialog the agent has open. permission and select carry options and a
// single-use promptId; form (OpenCode) carries fields answered all at once;
// unsupported is shown only (answered in the terminal), as is a dialog whose
// id was just used.
export interface AgentPrompt {
  promptId?: string
  kind:
    | 'permission'
    | 'select'
    | 'multiselect'
    | 'form'
    // A trust dialog the agent opens as it starts (a new folder, new hooks)
    | 'trust'
    // A message from another session Claude Code holds: body is the message
    | 'held'
    | 'unsupported'
  title: string
  body?: string
  // The card may not hold the dialog's start, or the whole command or file it
  // asks about. (A held message has held.truncated for that.)
  cut?: boolean
  // checked: a multiSelect option ticked; its digit toggles it
  options?: {
    index: number
    label: string
    detail?: string
    // What the option would look like (a Claude Code question's preview)
    preview?: string
    checked?: boolean
    // A trust dialog's option that trusts the folder or its hooks: asked
    // again before it is sent. A held message's option that delivers it.
    grants?: boolean
  }[]
  // Beside a held message: who sent it, in the sender's own words; why it is
  // held; truncated when only a part shows and all of it is delivered;
  // deliver when this client may deliver it
  held?: {
    from: string
    reason?: string
    truncated?: boolean
    deliver?: boolean
  }
  // The tabs of a question with several parts, answered one tab at a time
  steps?: { label: string; answered?: boolean; current?: boolean }[]
  // The question's "Type something" option, empty: answered with text
  freeText?: { index: number; label: string }
  // Claude Code refuses the dialog by itself when nobody answers in time
  autoBlock?: boolean
  // An OpenCode form's fields
  fields?: PromptField[]
  // An OpenCode permission's action (shell, edit...): its title and options
  // are worded here, in the app's language
  action?: string
  // A Claude Code question held for its hook, answered as data: cancel
  // leaves it to the terminal, whose dialog stays open
  hook?: boolean
  // An OpenCode form its question tool opened (not a tool's or an MCP
  // server's): several questions are asked one tab at a time
  question?: boolean
}

// One field of an OpenCode form. A string with options takes one of them,
// or other text when custom; multiselect takes several. It shows only while
// every condition of when holds.
export interface PromptField {
  key: string
  type: 'string' | 'number' | 'integer' | 'boolean' | 'multiselect'
  title?: string
  description?: string
  required?: boolean
  format?: 'email' | 'uri' | 'date' | 'date-time'
  placeholder?: string
  options?: {
    value: string
    label: string
    detail?: string
    preview?: string
  }[]
  custom?: boolean
  // The field takes a note beside its answer (a Claude Code question)
  notes?: boolean
  minLength?: number
  maxLength?: number
  minimum?: number
  maximum?: number
  minItems?: number
  maxItems?: number
  default?: FormValue
  when?: { key: string; op: 'eq' | 'neq'; value: unknown }[]
}

export type FormValue = string | number | boolean | string[]

// The working line the agent draws while a turn runs, read off its screen:
// what the terminal shows between two transcript writes.
export interface AgentActivity {
  // The spinner's word: "Incubating", "Working"
  label: string
  // Seconds the turn has run, when the line says
  elapsed?: number
  phase?: 'thinking' | 'hooks'
  // The line's own words for the phase: "still thinking", "running Stop hooks… 0/3"
  detail?: string
  // Tokens received as written: "15.8k"
  tokens?: string
  // Set once the turn is done, what it left running as the line writes it:
  // "2 shells", "1 shell, 1 monitor". label is then the turn's past word.
  background?: string
  // The provider refused and the agent tries again (OpenCode): the attempt
  // it is on and the provider's error
  retry?: { attempt: number; error?: string }
  // The reply the agent is drawing over its working line, as the terminal
  // shows it, before the transcript gets it (Claude Code)
  writing?: string
}

// One read of the agent's screen: its open dialog and its working line
export interface AgentScreenRead {
  prompt: AgentPrompt | null
  activity: AgentActivity | null
  // The message Claude Code proposes in its empty input box, "" when none
  suggestion: string
  // The suggestion is only the start the agent fit in a narrow pane
  suggestionCut: boolean
  // The messages waiting in the agent's queue, oldest first, as its screen
  // shows them
  queued: string[]
}

export async function fetchAgentPrompt(
  paneId: string,
  // Ask for the reply being written too (Settings → Chat → Show the
  // reply being written): without it the server reads none
  writing = false,
): Promise<AgentScreenRead> {
  const res = await fetch(
    agentPath(paneId, 'prompt') + (writing ? '?writing=1' : ''),
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  // A server before the working line sends no activity
  return {
    prompt: body.prompt ?? null,
    activity: body.activity ?? null,
    suggestion: typeof body.suggestion === 'string' ? body.suggestion : '',
    suggestionCut: body.suggestionCut === true,
    // A server before the queue sends none
    queued: Array.isArray(body.queued)
      ? body.queued.filter((q: unknown) => typeof q === 'string')
      : [],
  }
}

// A custom command or skill of the pane's project, its user or an enabled
// plugin, as listed by /agent/commands: never the file's body.
export interface AgentCommand {
  name: string
  description?: string
  // custom: an agent's command whose origin it does not tell (OpenCode's)
  source: 'project' | 'user' | 'plugin' | 'system' | 'custom'
  kind: 'command' | 'skill'
  // The arguments it takes, as its author wrote them (Claude Code's only;
  // none from a server that predates it)
  argumentHint?: string
}

export async function fetchAgentCommands(
  paneId: string,
): Promise<AgentCommand[]> {
  const res = await fetch(agentPath(paneId, 'commands'))
  if (!res.ok) throw await requestError(res)
  return (await res.json()).commands ?? []
}

// An answer to the dialog promptId names: an option's number, Escape, Right
// on a multiSelect tab, another tab of a question in several parts, text
// typed into the question's free-text option, or a form's fields
export type AgentChoice =
  | number
  | 'cancel'
  | 'next'
  | { step: number }
  | { text: string }
  | { answer: Record<string, FormValue>; notes?: Record<string, string> }

// The server's limit on a typed answer, in UTF-8 bytes
export const MAX_FREE_TEXT_BYTES = 1024

export async function answerAgentPrompt(
  paneId: string,
  promptId: string,
  choice: AgentChoice,
): Promise<void> {
  const res = await fetch(agentPath(paneId, 'answer'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ promptId, choice }),
  })
  if (!res.ok) throw await requestError(res)
}

// Files and changes (/api/mux/panes/{id}/files/*): reads, saves of a text
// file (saveFileContent) and creates of an empty one (createFile). Shapes match
// server/files.go and server/files_git.go. Every response carries the pane's
// root; a request sent with the root it saw gets a 409 with the new one once
// the pane's directory moves.

export interface FileEntry {
  name: string
  type: 'dir' | 'file' | 'symlink' | 'other'
  // What a symlink inside the root, or one leading into another worktree of
  // the repository, leads to; absent when it leaves the root otherwise
  target?: 'dir' | 'file' | 'other'
  size: number
  sensitive: boolean
}

export interface FilesTree {
  root: string
  isRepo: boolean
  // The pane's directory under root ("/"-separated), absent at the root;
  // absent from an older server
  dir?: string
  path: string
  entries: FileEntry[]
  truncated: boolean
  // root as Windows names it, when the server runs under WSL
  // (\\wsl.localhost\Ubuntu\home\u, or C:\x under /mnt/c)
  windowsRoot?: string
  // files/open-windows works for this client (WSL with interop, full role)
  windowsOpen?: boolean
  // files/open-local works for this client: the desktop app on the machine
  // the server runs on (its desktop socket), full role, not under WSL
  localOpen?: boolean
}

// The encodings the server reads and saves a text file in. The PWA only
// sees UTF-8: the server decodes on read and encodes back on save.
export type FileEncoding =
  'utf-8' | 'utf-16le' | 'utf-16be' | 'shift_jis' | 'euc-jp'

// A text file. hash: the sha256 of its bytes, sent back as a save's
// baseHash; size: their count. encoding: what text was decoded from, sent
// back with a save; bom: the file starts with its byte order mark (not in
// text). editable: a save would be taken; notEditable says why not
// (symlink, hardlink, not-writable, other-owner, mixed-eol, nul,
// denied-write, lossy-encoding, ...).
export interface TextFileContent {
  root: string
  path: string
  size: number
  text: string
  hash: string
  encoding: FileEncoding
  bom?: boolean
  editable: boolean
  notEditable?: string
}

export type FileContent =
  | TextFileContent
  | {
      root: string
      path: string
      size: number
      previewable: false
      reason: 'binary' | 'too-large' | 'not-regular'
    }
  // A file that usually holds secrets, asked for without reveal
  | { root: string; path: string; sensitive: true }

export interface ChangeEntry {
  path: string
  // The source of a rename or copy
  orig?: string
  // Index against HEAD (M A D R C T); worktree against the index (M D T, or
  // ? untracked). "" is unchanged on that side.
  staged: string
  unstaged: string
  conflict?: boolean
  sensitive: boolean
}

export interface GitChanges {
  root: string
  isRepo: boolean
  branch?: string
  entries: ChangeEntry[]
  truncated: boolean
}

export interface DiffLine {
  kind: 'ctx' | 'add' | 'del'
  old?: number
  new?: number
  text: string
  noNewline?: boolean
}

export interface DiffHunk {
  header: string
  lines: DiffLine[]
  // Names the hunk for applyChange; absent when it can only be applied with
  // the whole file (rename, mode change, binary, cut diff)
  id?: string
}

export interface FileDiff {
  root: string
  path: string
  binary?: boolean
  conflict?: boolean
  truncated: boolean
  sensitive?: boolean
  // A file read whole (untracked, conflict) that cannot be shown
  reason?: 'too-large' | 'not-regular'
  hunks: DiffHunk[] | null
  // The sha256 of the worktree file an unstaged diff was taken against: the
  // baseHash a discard of the whole file sends
  worktreeHash?: string
}

// What a files request reads: the pane's root, or with place one of the
// folders the operator allowed (a Place, by its id from fetchPlaces).
// Changes (status, diff, apply, the last commit) is the pane's only.
export interface FilesTarget {
  paneId: string
  place?: string
}

// A list sends the parameter once per value (exclude=a&exclude=b)
export function filesUrl(
  target: FilesTarget,
  op: string,
  query: Record<string, string | string[] | undefined>,
): string {
  const params = new URLSearchParams()
  for (const [k, v] of Object.entries({ ...query, place: target.place }))
    for (const one of Array.isArray(v) ? v : [v]) if (one) params.append(k, one)
  const qs = params.toString()
  return `${apiBase()}/panes/${encodeURIComponent(target.paneId)}/files/${op}${qs ? `?${qs}` : ''}`
}

async function filesGet<T>(
  target: FilesTarget,
  op: string,
  query: Record<string, string | undefined>,
  signal?: AbortSignal,
): Promise<T> {
  const url = filesUrl(target, op, query)
  const res = await (signal ? fetch(url, { signal }) : fetch(url))
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// A folder the operator allowed with --allow-path; path is its root as
// files/tree reports it
export interface FilesPlace {
  id: string
  name: string
  path: string
}

// The Places a full client may open (none for a view-only one)
export async function fetchPlaces(): Promise<FilesPlace[]> {
  const res = await fetch(`${apiBase()}/files/places`)
  if (!res.ok) throw await requestError(res, true)
  const data: { places?: FilesPlace[] } = await res.json()
  return data.places ?? []
}

// One directory ("" is the root). root: the root the client saw, if any.
// now: the pane's root is taken from where the pane is now, without the
// server waiting for it to settle (the user asked: Refresh)
export function fetchFilesTree(
  target: FilesTarget,
  path: string,
  root?: string,
  now?: boolean,
): Promise<FilesTree> {
  return filesGet(target, 'tree', { path, root, now: now ? '1' : undefined })
}

// encoding: read the file as that instead of the one the server detects
// (which also opens a file it would call binary).
export function fetchFileContent(
  target: FilesTarget,
  path: string,
  opts: {
    root?: string
    reveal?: boolean
    encoding?: FileEncoding
    signal?: AbortSignal
  } = {},
): Promise<FileContent> {
  return filesGet(
    target,
    'content',
    {
      path,
      root: opts.root,
      reveal: opts.reveal ? '1' : undefined,
      encoding: opts.encoding,
    },
    opts.signal,
  )
}

// A save gets longer than a read: up to 6 MiB of JSON from a slow link.
export const SAVE_TIMEOUT_MS = 30_000

export interface SavedFile {
  root: string
  path: string
  size: number
  hash: string
  // What the file is in now: the one it was read from, or utf-8 after a
  // save as UTF-8
  encoding: FileEncoding
  bom?: boolean
}

// Replaces the whole text of path, read with baseHash, under root (the root
// it was read from: a 409 with the new one once it moved). A refusal is a
// RequestError with the server's code (changed, sensitive, permission,
// not_editable, not_text, too_large, busy, unencodable with line and
// char); a timeout or a dropped connection throws something else, after
// which the save may or may not have been made (saving again is safe: the
// same text is not a conflict). encoding is the one text was read from
// (absent only for a draft from before encodings, which the server takes
// for a UTF-8 file alone); saveAs 'utf-8' writes it as UTF-8 without a BOM
// instead.
export async function saveFileContent(
  target: FilesTarget,
  save: {
    root: string
    path: string
    baseHash: string
    text: string
    reveal: boolean
    encoding?: FileEncoding
    saveAs?: 'utf-8'
  },
): Promise<SavedFile> {
  const { root, ...body } = save
  const res = await fetch(filesUrl(target, 'content', { root }), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

export interface CreatedFile {
  root: string
  path: string
}

// A file the pane's agent named outside its folder and every Place, opened
// read only: place is the id the Files read routes (content, raw, document)
// take for it, path its name under root (its folder). A refusal is a
// RequestError with the server's code: not_mentioned (the agent's
// transcript does not hold the path), not_allowed, not_found.
export interface MentionedFile {
  place: string
  root: string
  path: string
}

// session: a past session of the pane's folder (the History), whose
// transcript is read instead of the live one.
export async function openMentionedFile(
  paneId: string,
  path: string,
  session?: { agent: string; id: string },
): Promise<MentionedFile> {
  const res = await fetch(filesUrl({ paneId }, 'mentioned', {}), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(
      session ? { path, agent: session.agent, session: session.id } : { path },
    ),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Creates path under root as an empty file, with the directories missing
// above it; never replaces anything. The text then goes through
// saveFileContent. A refusal is a RequestError with the server's code
// (exists, not_directory, symlink, not_allowed, sensitive, permission,
// invalid_name, busy), or a 409 with the root once it moved; a timeout or a
// dropped connection throws something else, after which the file may or may
// not have been made.
export async function createFile(
  target: FilesTarget,
  // dir: an empty directory instead of a file
  create: { root: string; path: string; reveal: boolean; dir?: boolean },
): Promise<CreatedFile> {
  const { root, ...body } = create
  const res = await fetch(filesUrl(target, 'create', { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// One path files/find matched: ignored (a repo's ignored file, searched
// with ignored), sensitive (a name that usually holds secrets).
export interface FindResult {
  path: string
  ignored: boolean
  sensitive: boolean
}

// truncated: more than the 200 results matched. incomplete: the search
// stopped early in a large tree, so some files may be missing.
export interface FindResponse {
  root: string
  isRepo: boolean
  results: FindResult[]
  truncated: boolean
  incomplete: boolean
}

export interface FindQuery {
  q: string
  root?: string
  // A repo's ignored files too
  ignored: boolean
  // Directory names never searched for ignored files, nor outside a repo
  exclude: string[]
  // Read the file list again (the user refreshed)
  fresh?: boolean
}

// Files under the pane's root whose path matches q, best first
export async function findFiles(
  target: FilesTarget,
  query: FindQuery,
  signal?: AbortSignal,
): Promise<FindResponse> {
  const url = filesUrl(target, 'find', {
    q: query.q,
    root: query.root,
    ignored: query.ignored ? '1' : undefined,
    exclude: query.exclude,
    fresh: query.fresh ? '1' : undefined,
  })
  const res = await fetch(url, { signal })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// One matching line of files/search. text is the line, or a window of it
// around its first match when long; col is where that window starts in the
// line and ranges the matches inside it ([start, end)), both in UTF-16 code
// units, so they index text as a JS string. line is 1-based.
export interface SearchMatch {
  line: number
  text: string
  col: number
  ranges: [number, number][]
}

// more: matching lines of this file past the 100 sent
export interface SearchFile {
  path: string
  matches: SearchMatch[]
  more: number
}

// Files of the list the search did not read: sensitive names, dot-paths
// under a home folder, binary (or not UTF-8) and larger than 1 MiB.
export interface SearchSkipped {
  sensitive: number
  hidden: number
  binary: number
  tooLarge: number
}

// truncated: 2000 lines were sent and more matched. incomplete: some files
// were not searched (time or size budget, a list cut short) or a very long
// line was matched on its start only.
export interface SearchResponse {
  root: string
  isRepo: boolean
  files: SearchFile[]
  truncated: boolean
  incomplete: boolean
  skipped: SearchSkipped
}

export interface SearchQuery {
  // Searched as typed, never trimmed
  q: string
  root?: string
  matchCase: boolean
  wholeWord: boolean
  regex: boolean
  // Globs a path must match one of / must match none of
  files: string[]
  skip: string[]
  // Directory names never walked outside a repo (find's, shares its list)
  exclude: string[]
  // Read the file list again (the user refreshed)
  fresh?: boolean
}

// The lines of the files under the pane's root that match q, grouped by
// file in path order. A refusal is a RequestError with the server's code
// (invalid_regex, invalid_glob, invalid_exclude, busy), or a 409 with the
// root once it moved.
export async function searchFiles(
  target: FilesTarget,
  query: SearchQuery,
  signal?: AbortSignal,
): Promise<SearchResponse> {
  const url = filesUrl(target, 'search', {
    q: query.q,
    root: query.root,
    case: query.matchCase ? '1' : undefined,
    word: query.wholeWord ? '1' : undefined,
    regex: query.regex ? '1' : undefined,
    files: query.files,
    skip: query.skip,
    exclude: query.exclude,
    fresh: query.fresh ? '1' : undefined,
  })
  const res = await fetch(url, { signal })
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// A file's size and the sha256 a delete takes as its baseHash, never its
// contents (a sensitive file's too). hash is absent past 512 MiB, or for
// something other than a regular file.
export interface FileHash {
  root: string
  path: string
  size: number
  hash?: string
}

export function fetchFileHash(
  target: FilesTarget,
  path: string,
  root?: string,
): Promise<FileHash> {
  return filesGet(target, 'content', { path, root, hash: '1' })
}

export interface DeletedFile {
  root: string
  path: string
  // In the trash under this id, for restoreFile; absent for a permanent delete
  trashId?: string
  size?: number
  permanent?: boolean
}

// Deletes path under root: a file (read with baseHash) goes to the trash, an
// empty directory is removed. permanent: the trash is on another file system
// and the user said to delete the file for good. A refusal is a
// RequestError with the server's code (cross_device, changed, not_empty,
// symlink, not_allowed, sensitive, permission, read_only, hardlink,
// too_large, busy, trash_unavailable), or a 409 with the root once it moved.
export async function deleteFile(
  target: FilesTarget,
  del: {
    root: string
    path: string
    kind: 'file' | 'dir'
    baseHash?: string
    reveal: boolean
    permanent: boolean
  },
): Promise<DeletedFile> {
  const { root, ...body } = del
  const res = await fetch(filesUrl(target, 'delete', { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Moves the file path to newPath under root (a rename, or a move to another
// directory, made when missing), never replacing anything there. The answer
// is the new path as the server cleaned it. A refusal is a RequestError with
// the server's code (exists with path, changed with path when the file
// stayed elsewhere, cross_device, in_use, not_file, symlink, not_directory,
// not_allowed, sensitive, permission, read_only, storage_full, invalid_name,
// invalid_path, busy), a 404 once the file is gone, or a 409 with the root
// once it moved.
export async function renameFile(
  target: FilesTarget,
  rename: { root: string; path: string; newPath: string; reveal: boolean },
): Promise<CreatedFile> {
  const { root, ...body } = rename
  const res = await fetch(filesUrl(target, 'rename', { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Has Windows open the file or folder path under root with its default
// program, on the machine the server runs on (WSL), or show it selected in
// Explorer (select). A refusal is a
// RequestError with the server's code (unavailable, sensitive, not_allowed,
// symlink, not_file, windows_name, runs_program without run, busy), a 404
// once the file is gone, or a 409 with the root once it moved.
export async function openInWindows(
  target: FilesTarget,
  open: {
    root: string
    path: string
    reveal: boolean
    run?: boolean
    select?: boolean
  },
): Promise<void> {
  const { root, ...body } = open
  const res = await fetch(filesUrl(target, 'open-windows', { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
}

// Puts a deleted file (or directory) back at its path, never replacing
// anything there (409 exists).
export async function restoreFile(
  target: FilesTarget,
  restore: { root: string; trashId: string; reveal: boolean },
): Promise<CreatedFile> {
  const { root, ...body } = restore
  const res = await fetch(filesUrl(target, 'restore', { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// One entry of the root's trash. expiresAt: when the sweep removes it at the
// latest (sooner once the trash outgrows its size cap). sensitive: restoring
// it takes reveal.
export interface TrashEntry {
  trashId: string
  path: string
  kind: 'file' | 'dir' | 'discard'
  deletedAt: string
  expiresAt: string
  size: number
  sensitive?: boolean
}

export interface TrashList {
  root: string
  entries: TrashEntry[]
  // More than the 500 newest, which are all that is listed
  truncated?: boolean
}

// What was deleted under root (required: never the trash of a directory the
// pane moved to), newest first. Full clients only.
export function fetchTrash(
  target: FilesTarget,
  root: string,
): Promise<TrashList> {
  return filesGet(target, 'trash', { root })
}

async function trashPost<T>(
  target: FilesTarget,
  op: string,
  root: string,
  body: unknown,
): Promise<T> {
  const res = await fetch(filesUrl(target, op, { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Removes one entry of root's trash for good. A refusal is a RequestError
// with the server's code (not_in_trash once it is gone or was deleted under
// another root, trash_unavailable), or a 409 with the root once it moved.
export function deleteTrashEntry(
  target: FilesTarget,
  del: { root: string; trashId: string },
): Promise<{ root: string; trashId: string }> {
  return trashPost(target, 'trash/delete', del.root, { trashId: del.trashId })
}

// Removes for good the entries of root's trash listed in trashIds (1 to 500),
// never another: removed counts those that went, failed those that could not
// (they stay listed); an id already gone counts as neither.
export function emptyTrash(
  target: FilesTarget,
  empty: { root: string; trashIds: string[] },
): Promise<{ root: string; removed: number; failed: number }> {
  return trashPost(target, 'trash/empty', empty.root, {
    trashIds: empty.trashIds,
  })
}

export type ChangeAction = 'stage' | 'unstage' | 'discard'

export interface AppliedChange {
  root: string
  path: string
  // A discard kept the previous file in the trash under this id, for
  // restoreFile; absent for a deleted file made again or a permanent delete
  trashId?: string
  permanent?: boolean
}

// Stages, unstages or discards one entry of fetchGitChanges, or one hunk of
// its diff (hunk: DiffHunk.id). A discard of a whole changed or untracked
// file sends the hash of the file the user saw (baseHash). A refusal is a
// RequestError with the server's code (stale_hunk, index_locked, filtered,
// conflict, unsupported, hunk_unsupported, not_changed, too_large, busy,
// changed, sensitive, cross_device, trash_unavailable, not_editable), or a
// 409 with the root once it moved.
export async function applyChange(
  paneId: string,
  change: {
    root: string
    action: ChangeAction
    path: string
    orig?: string
    hunk?: string
    baseHash?: string
    reveal: boolean
    permanent?: boolean
  },
): Promise<AppliedChange> {
  const { root, ...body } = change
  const res = await fetch(filesUrl({ paneId }, 'changes/apply', { root }), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

export function fetchGitChanges(
  paneId: string,
  root?: string,
): Promise<GitChanges> {
  return filesGet({ paneId }, 'changes', { root })
}

// The diff of one entry of fetchGitChanges, from its staged or unstaged side
export function fetchFileDiff(
  paneId: string,
  entry: { path: string; orig?: string },
  opts: { staged: boolean; root?: string; reveal?: boolean },
): Promise<FileDiff> {
  return filesGet({ paneId }, 'diff', {
    path: entry.path,
    orig: entry.orig,
    staged: opts.staged ? '1' : undefined,
    reveal: opts.reveal ? '1' : undefined,
    root: opts.root,
  })
}

export interface CommitFile {
  path: string
  // The source of a rename or copy
  orig?: string
  // M A D R C T, against the commit's first parent
  status: string
  sensitive: boolean
}

export interface CommitInfo {
  hash: string
  parents: string[]
  author: string
  // Author date, Unix seconds
  time: number
  message: string
  files: CommitFile[]
  truncated: boolean
}

export interface LastCommit {
  root: string
  isRepo: boolean
  // Absent before the first commit
  commit?: CommitInfo
}

// HEAD of the pane's repo and the files it changed (server/files_git_commit.go)
export function fetchLastCommit(
  paneId: string,
  root?: string,
): Promise<LastCommit> {
  return filesGet({ paneId }, 'commit', { root })
}

// The diff of one file of fetchLastCommit; a 409 head_moved once HEAD is
// another commit than hash
export function fetchCommitDiff(
  paneId: string,
  hash: string,
  file: { path: string; orig?: string },
  opts: { root?: string; reveal?: boolean },
): Promise<FileDiff> {
  return filesGet({ paneId }, 'commit/diff', {
    commit: hash,
    path: file.path,
    orig: file.orig,
    reveal: opts.reveal ? '1' : undefined,
    root: opts.root,
  })
}

export interface BlameCommit {
  author: string
  // Author date, Unix seconds
  time: number
  summary: string
}

// A run of lines (start is 1-based); commit is absent in uncommitted
export interface BlameRange {
  start: number
  count: number
  commit?: string
}

// Who last changed each line of a file (server/files_git_blame.go): lines
// is how many lines git blamed, which the view compares with its own
export interface FileBlame {
  root: string
  path: string
  lines: number
  commits: Record<string, BlameCommit>
  ranges: BlameRange[]
  uncommitted: BlameRange[]
}

// The blame of the file as read with hash (FileContent.hash). A refusal is a
// RequestError with the server's code (not_repo, not_tracked, too_large,
// file_changed: the file is other bytes now); a sensitive file not revealed
// answers { sensitive: true }.
export async function fetchFileBlame(
  target: FilesTarget,
  path: string,
  opts: { hash: string; root?: string; reveal?: boolean },
  signal?: AbortSignal,
): Promise<FileBlame | { sensitive: true }> {
  const res = await fetch(
    filesUrl(target, 'blame', {
      path,
      hash: opts.hash,
      reveal: opts.reveal ? '1' : undefined,
      root: opts.root,
    }),
    { signal },
  )
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// Which version of an image files/raw reads. Without side, the file in the
// working tree (Files view); with it, one side of a git status entry, as
// fetchFileDiff picks the entry (Changes view).
export interface ImageQuery {
  root?: string
  reveal?: boolean
  side?: 'old' | 'new'
  staged?: boolean
  orig?: string
}

// An image under the pane's root (server/files_raw.go), for a blob: URL.
// A refusal is a RequestError with the server's code (too_large,
// too_many_pixels, not_image, lfs_pointer, busy, no_version, sensitive).
export async function fetchFileImage(
  target: FilesTarget,
  path: string,
  opts: ImageQuery = {},
  signal?: AbortSignal,
): Promise<Blob> {
  const res = await fetch(
    filesUrl(target, 'raw', {
      path,
      orig: opts.orig,
      side: opts.side,
      staged: opts.staged ? '1' : undefined,
      reveal: opts.reveal ? '1' : undefined,
      root: opts.root,
    }),
    { signal },
  )
  if (!res.ok) throw await requestError(res, true)
  return res.blob()
}

// Which document files/document reads: the file in the working tree.
export interface DocumentQuery {
  root?: string
  reveal?: boolean
}

// A PDF, .xlsx or .docx under the pane's root (server/files_document.go),
// for a worker to parse. A refusal is a RequestError with the server's code
// (too_large with size, not_document, encrypted, lfs_pointer, busy,
// sensitive); a body cut short (fewer bytes than the server announced) is
// one with code interrupted and status 0.
export async function fetchFileDocument(
  target: FilesTarget,
  path: string,
  opts: DocumentQuery = {},
  signal?: AbortSignal,
): Promise<Blob> {
  const res = await fetch(
    filesUrl(target, 'document', {
      path,
      reveal: opts.reveal ? '1' : undefined,
      root: opts.root,
    }),
    { signal },
  )
  if (!res.ok) throw await requestError(res, true)
  const interrupted = () =>
    new RequestError(0, 'interrupted', 'the download was cut off')
  let blob: Blob
  try {
    blob = await res.blob()
  } catch (err) {
    if (signal?.aborted) throw err
    throw interrupted()
  }
  // Content-Length counts the bytes as sent: compressed by a proxy, it says
  // nothing of the file's size
  const length = res.headers.has('Content-Encoding')
    ? Number.NaN
    : Number(res.headers.get('Content-Length') ?? Number.NaN)
  if (Number.isFinite(length) && blob.size !== length) throw interrupted()
  return blob
}

// Which file files/download sends (server/files_download.go).
export interface DownloadQuery {
  root?: string
  reveal?: boolean
}

// What files/download?check=1 found: the download would send size bytes.
export interface DownloadCheck {
  root: string
  path: string
  size: number
}

export function fileDownloadUrl(
  target: FilesTarget,
  path: string,
  opts: DownloadQuery = {},
): string {
  return filesUrl(target, 'download', {
    path,
    reveal: opts.reveal ? '1' : undefined,
    root: opts.root,
  })
}

// The download's checks without its bytes, so a refusal can be told: a link
// that downloads never tells the page why it failed. A refusal is a
// RequestError with the server's code (sensitive, not_allowed, symlink,
// not_file, too_large, busy, view_only, changed), a 404, or a 409 with root.
export async function checkFileDownload(
  target: FilesTarget,
  path: string,
  opts: DownloadQuery = {},
): Promise<DownloadCheck> {
  const res = await fetch(`${fileDownloadUrl(target, path, opts)}&check=1`)
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

// The file's bytes, for the iOS home-screen app's share sheet.
export async function fetchFileDownload(
  url: string,
  signal?: AbortSignal,
): Promise<Blob> {
  const res = await fetch(url, { signal })
  if (!res.ok) throw await requestError(res, true)
  return res.blob()
}

// A paired device as /api/mux/devices lists it (never its token).
export interface PairedDevice {
  id: string
  name: string
  role: 'full' | 'view'
  createdAt: string
  lastUsedAt: string
  // The device this page runs on
  current: boolean
  // When it stops signing in (RFC 3339), null without a limit
  validUntil: string | null
  // Past validUntil: refused until revoked
  expired: boolean
  // "password" (a password sign-in, the CLI or a terminal), "unknown" (paired
  // before this was kept) or the id of the device that paired it
  pairedBy: string
  // That device's name, while it is still paired
  pairedByName?: string
}

// A pairing code: shown once, spent by the first device that enters it.
export interface PairingCode {
  // XXXXX-XXXXX
  code: string
  expiresAt: string
  // Seconds left when the server answered: counted from the reply, not
  // against this device's clock
  expiresIn?: number
  // /pair?code=… on the host this page reached
  url: string
  // The link as a QR code (data:image/png), drawn by the server
  qr?: string
  // How long the new device stays signed in once paired, in seconds, as the
  // server accepted it (cut to this device's own limit); 0 is no limit
  validFor?: number
}

// Lists the paired devices. Throws RequestError when refused (view_only,
// unsupported without sign-in or a usable state dir).
export async function fetchDevices(
  signal?: AbortSignal,
): Promise<PairedDevice[]> {
  const res = await fetch(`${LOCAL_API}/devices`, {
    signal: signal ?? AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return (await res.json()).devices ?? []
}

// Makes a code another device signs in with, for 5 minutes. An empty name
// lets that device name itself; validFor (seconds, null: no limit) is how
// long that device stays signed in. Throws RequestError (too_many_codes,
// invalid_name, invalid_role, invalid_validity, full_needs_password).
export async function createPairingCode(
  role: 'full' | 'view',
  name: string,
  validFor: number | null = null,
): Promise<PairingCode> {
  const res = await fetch(`${LOCAL_API}/devices/pair`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(
      validFor === null ? { role, name } : { role, name, validFor },
    ),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// A browser signed in with the password, as /api/mux/signins lists it
// (never its token or cookie).
export interface SignedInBrowser {
  // 16 hex characters
  id: string
  createdAt: string
  lastUsedAt: string
  expiresAt: string
  // How it signed in: the sign-in form, Basic auth or a link from the CLI
  via: 'form' | 'basic' | 'link'
  // The address it signed in from (behind tailscale serve: loopback)
  ip: string
  // Cleaned by the server: no control or format characters, 200 bytes
  userAgent: string
  // The browser this page runs in
  current: boolean
}

export interface SignedInBrowsers {
  sessions: SignedInBrowser[]
  // This client may sign browsers out: a paired device only lists them
  canRevoke: boolean
}

// Lists the browsers signed in with the password. Throws RequestError when
// refused (view_only, unsupported without sign-in).
export async function fetchSignins(
  signal?: AbortSignal,
): Promise<SignedInBrowsers> {
  const res = await fetch(`${LOCAL_API}/signins`, {
    signal: signal ?? AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return { sessions: body.sessions ?? [], canRevoke: body.canRevoke === true }
}

// Signs one browser out: its next request is refused and its streams close.
// Throws RequestError (unknown_session, full_needs_password).
export async function revokeSignin(id: string): Promise<void> {
  const res = await fetch(`${LOCAL_API}/signins/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
}

// devicesKept: a sign-out signed the browsers out, but the devices they
// paired could not be revoked.
export function devicesKept(err: unknown): boolean {
  return err instanceof RequestError && err.code === 'devices_not_revoked'
}

// Signs out every browser but this one. Resolves to how many went.
export async function revokeOtherSignins(): Promise<number> {
  const res = await fetch(`${LOCAL_API}/signins`, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json().catch(() => ({}))
  return typeof body.revoked === 'number' ? body.revoked : 0
}

// Revokes a device and every device it paired: their next requests are
// refused and their streams close. Resolves to the ids revoked, id first.
export async function revokeDevice(id: string): Promise<string[]> {
  const res = await fetch(`${LOCAL_API}/devices/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json().catch(() => ({}))
  return Array.isArray(body.revoked) ? body.revoked : [id]
}

// A prompt template every device of this server shares. updated changes
// with each save: a change or a delete names the one it read.
export interface PromptTemplate {
  // 16 hex characters
  id: string
  name: string
  text: string
  updated: string
}

export interface PromptTemplates {
  templates: PromptTemplate[]
  // A newer Termote saved them: nothing can change them here
  readOnly: boolean
}

const templatesPath = `${apiBase()}/templates`

async function templateRequest(
  url: string,
  method: string,
  body?: unknown,
  timeoutMs = REQUEST_TIMEOUT_MS,
): Promise<Response> {
  const res = await fetch(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(timeoutMs),
  })
  if (!res.ok) throw await requestError(res)
  return res
}

// Lists the templates by name. Throws RequestError (templates_unavailable).
export async function fetchTemplates(
  signal?: AbortSignal,
): Promise<PromptTemplates> {
  const res = await fetch(templatesPath, {
    signal: signal ?? AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return { templates: body.templates ?? [], readOnly: body.readOnly === true }
}

// Saves a new template. Throws RequestError (invalid_template with field,
// name_taken, too_many, newer_format, view_only).
export async function createTemplate(t: {
  name: string
  text: string
}): Promise<PromptTemplate> {
  const res = await templateRequest(templatesPath, 'POST', t)
  return (await res.json()).template
}

// Saves a change to the template as it was when updated was read. Throws
// RequestError: conflict carries the template as it is now, not_found when
// another device deleted it.
export async function updateTemplate(
  id: string,
  t: { name: string; text: string; updated: string },
): Promise<PromptTemplate> {
  const res = await templateRequest(
    `${templatesPath}/${encodeURIComponent(id)}`,
    'PUT',
    t,
  )
  return (await res.json()).template
}

// Deletes the template as it was when updated was read (conflict otherwise).
export async function deleteTemplate(
  id: string,
  updated: string,
): Promise<void> {
  const q = new URLSearchParams({ updated })
  await templateRequest(
    `${templatesPath}/${encodeURIComponent(id)}?${q}`,
    'DELETE',
  )
}

export interface TemplateImportPreview {
  // The names as imported: new ones, and those replacing a template of the
  // same name (any case)
  added: string[]
  replaced: string[]
}

// What importing list would do, as the server works it out; nothing is
// saved. Throws RequestError (invalid_template or duplicate_name with
// index, too_many).
export async function previewTemplateImport(
  list: { name: string; text: string }[],
): Promise<TemplateImportPreview> {
  const res = await templateRequest(
    `${templatesPath}/import?dryRun=1`,
    'POST',
    {
      templates: list,
    },
  )
  const body = await res.json()
  return { added: body.added ?? [], replaced: body.replaced ?? [] }
}

// Imports list as one change: replace is what the preview said it
// replaces; when that changed since, it throws RequestError import_changed
// and saves nothing. Resolves to how many were added and replaced.
export async function importTemplates(
  list: { name: string; text: string }[],
  replace: string[],
): Promise<{ added: number; replaced: number }> {
  const res = await templateRequest(`${templatesPath}/import`, 'POST', {
    templates: list,
    replace,
  })
  const body = await res.json()
  return { added: body.added ?? 0, replaced: body.replaced ?? 0 }
}

// Tasks (/api/mux/panes/{id}/tasks*, /api/mux/tasks*). Shapes match
// server/tasks.go and server/task_store.go.

// A script of package.json; hooks names its pre and post scripts, which
// the package manager runs around it
export interface ScriptTask {
  name: string
  command: string
  hooks?: string[]
  // The command was cut for the list (it runs whole)
  truncated?: boolean
}

// A task the user defined: a name and the command line it runs in the
// pane's root. updated changes with each save.
export interface UserTask {
  // 16 hex characters
  id: string
  name: string
  command: string
  updated: string
}

// A task of another build tool or task runner (Gradle, Cargo, a justfile,
// ...). command is the line that runs it; detail what the file says it runs
// (a script's body), cut for the list when truncated.
export interface ToolTask {
  name: string
  command: string
  detail?: string
  truncated?: boolean
  hooks?: string[]
}

// One tool's tasks in the root: tool is also the kind a run names, file the
// file they were read from
export interface ToolGroup {
  tool: string
  label: string
  file: string
  tasks: ToolTask[]
}

// script, make, user or a ToolGroup's tool (the server checks it)
export type TaskKind = string

// running until it printed its end marker (exited, with its code), its
// shell came back without one (ended: the screen was cleared) or its tab
// closed (gone). The server forgets runs when it restarts.
export type TaskRunState = 'running' | 'exited' | 'ended' | 'gone'

export interface TaskRun {
  runId: string
  tabId: string
  paneId: string
  // Names the run's markers in the pane's text
  nonce: string
  state: TaskRunState
  code?: number
}

export interface PaneTasks {
  root: string
  // What runs the scripts (npm, pnpm, yarn, bun); empty without
  // package.json
  packageManager: string
  scripts: ScriptTask[]
  // The Makefile make reads, empty without one
  makefile: string
  makeTargets: { name: string }[]
  userTasks: UserTask[]
  // The other tools' tasks, in the server's order
  toolGroups: ToolGroup[]
  // The last run of each task, by kind:name (user:id)
  runs: Record<string, TaskRun>
  // Scripts, targets and tool tasks left out (a name the view cannot run,
  // or past the server's limit)
  skipped: number
  // Files too large to read
  tooLarge: string[]
  // Files there that could not be read as their tool's
  unreadable: string[]
}

const tasksUrl = (paneId: string, op = '') =>
  `${apiBase()}/panes/${encodeURIComponent(paneId)}/tasks${op}`

// What the pane's root offers to run. root: the root the client saw, if
// any (409 root_changed with the new one otherwise).
export async function fetchTasks(
  paneId: string,
  root?: string,
): Promise<PaneTasks> {
  const qs = root ? `?${new URLSearchParams({ root })}` : ''
  const res = await fetch(tasksUrl(paneId) + qs, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return {
    root: body.root ?? '',
    packageManager: body.packageManager ?? '',
    scripts: body.scripts ?? [],
    makefile: body.makefile ?? '',
    makeTargets: body.makeTargets ?? [],
    userTasks: body.userTasks ?? [],
    toolGroups: body.toolGroups ?? [],
    runs: body.runs ?? {},
    skipped: body.skipped ?? 0,
    tooLarge: body.tooLarge ?? [],
    unreadable: body.unreadable ?? [],
  }
}

export interface TaskRunStart {
  runId: string
  tabId: string
  paneId: string
  nonce: string
  // The tab of the task's last run was used again
  reused: boolean
}

// A run waits for a new tab's shell to start (rc files): longer than a read
export const TASK_RUN_TIMEOUT_MS = 40_000

// Runs a task of the pane's root in a tab at that root. The task is named,
// never sent: the server reads the root again. Throws RequestError
// (task_running with runId and tabId, root_changed, task_not_found,
// unknown_task_kind, unsupported_shell, shell_busy, no_client, tab_gone).
export async function runTask(
  paneId: string,
  req: {
    kind: TaskKind
    name?: string
    id?: string
    root: string
    newTab?: boolean
  },
): Promise<TaskRunStart> {
  const res = await fetch(tasksUrl(paneId, '/run'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
    signal: AbortSignal.timeout(TASK_RUN_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return res.json()
}

// Runs this server's own update in a new tab of the pane's group: the server
// builds the line from how it was installed, the client only names it, and
// any root will do. Throws RequestError (update_unsupported, task_running
// with runId and tabId, unsupported_shell, shell_busy, no_client).
export function runTermoteUpdate(paneId: string): Promise<TaskRunStart> {
  return runTask(paneId, { kind: 'termote', name: 'update', root: '' })
}

// How the terminal backend is updated, as the server found it: its install
// kind, its version and the newer one when known, and either a button (the
// mux-update task runs command), the command or release page to use by
// hand, or nothing. warnings are codes, each a sentence in Settings.
export interface MuxUpdate {
  backend: string
  kind: string
  version?: string
  serverVersion?: string
  latest?: string
  newer: boolean
  action: 'button' | 'command' | 'none'
  command?: string
  url?: string
  warnings: string[]
  // The backend Settings suggests to move to; only for tmux, psmux, Zellij
  switchTo?: SwitchTarget
}

export type SwitchTarget = 'hc' | 'herdr'

// The server reads the backend's version and a newer one (each source with
// its own 10 s limit) before it answers
export const MUX_UPDATE_TIMEOUT_MS = 35_000

const MUX_UPDATE_ACTIONS = new Set(['button', 'command', 'none'])

// Reads how the terminal backend is updated, given up after
// MUX_UPDATE_TIMEOUT_MS or when signal aborts. Throws RequestError.
export async function fetchMuxUpdate(signal?: AbortSignal): Promise<MuxUpdate> {
  const ac = new AbortController()
  const stop = () => ac.abort()
  const timer = setTimeout(stop, MUX_UPDATE_TIMEOUT_MS)
  if (signal?.aborted) stop()
  signal?.addEventListener('abort', stop)
  let res: Response
  try {
    res = await fetch(`${apiBase()}/mux-update`, { signal: ac.signal })
  } finally {
    clearTimeout(timer)
    signal?.removeEventListener('abort', stop)
  }
  if (!res.ok) throw await requestError(res, true)
  const b = await res.json()
  const text = (v: unknown) => (typeof v === 'string' && v ? v : undefined)
  // Only an https link is offered: the server names fixed release pages
  const url = text(b.url)
  return {
    backend: text(b.backend) ?? '',
    kind: text(b.kind) ?? '',
    version: text(b.version),
    serverVersion: text(b.serverVersion),
    latest: text(b.latest),
    newer: b.newer === true,
    action: MUX_UPDATE_ACTIONS.has(b.action) ? b.action : 'none',
    command: text(b.command),
    url: url?.startsWith('https://') ? url : undefined,
    warnings: Array.isArray(b.warnings)
      ? b.warnings.filter((w: unknown): w is string => typeof w === 'string')
      : [],
    switchTo:
      b.switchTo === 'hc' || b.switchTo === 'herdr' ? b.switchTo : undefined,
  }
}

// Runs the terminal backend's update in a new tab of the pane's group: the
// server builds the line again from a fresh read, the client only names
// it. Throws RequestError (update_unsupported, task_running with runId and
// tabId, unsupported_shell, shell_busy, no_client).
export function runMuxUpdate(paneId: string): Promise<TaskRunStart> {
  return runTask(paneId, { kind: 'termote', name: 'mux-update', root: '' })
}

// A run's state now. Throws RequestError run_not_found once the server
// forgot it (it restarted).
export async function fetchTaskRun(
  runId: string,
): Promise<{ state: TaskRunState; code?: number }> {
  const res = await fetch(
    `${apiBase()}/tasks/runs/${encodeURIComponent(runId)}`,
    {
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    },
  )
  if (!res.ok) throw await requestError(res, true)
  return res.json()
}

const userTasksPath = `${apiBase()}/tasks`

export interface UserTasks {
  tasks: UserTask[]
  // A newer Termote saved them: nothing can change them here
  readOnly: boolean
}

// Lists the user's tasks by name. Throws RequestError (tasks_unavailable).
export async function fetchUserTasks(signal?: AbortSignal): Promise<UserTasks> {
  const res = await fetch(userTasksPath, {
    signal: signal ?? AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return { tasks: body.tasks ?? [], readOnly: body.readOnly === true }
}

// Saves a new task. Throws RequestError (invalid_task with field,
// name_taken, too_many, newer_format, busy).
export async function createUserTask(t: {
  name: string
  command: string
}): Promise<UserTask> {
  const res = await templateRequest(userTasksPath, 'POST', t)
  return (await res.json()).task
}

// Saves a change to the task as it was when updated was read: conflict
// carries the task as it is now, not_found when another device deleted it.
export async function updateUserTask(
  id: string,
  t: { name: string; command: string; updated: string },
): Promise<UserTask> {
  const res = await templateRequest(
    `${userTasksPath}/${encodeURIComponent(id)}`,
    'PUT',
    t,
  )
  return (await res.json()).task
}

export async function deleteUserTask(
  id: string,
  updated: string,
): Promise<void> {
  const q = new URLSearchParams({ updated })
  await templateRequest(
    `${userTasksPath}/${encodeURIComponent(id)}?${q}`,
    'DELETE',
  )
}

// The job ledger (/api/mux/jobs*): the work an orchestrator agent handed to
// the agents in other panes. Shapes match server/job_store.go,
// server/job_grants.go and server/job_routes.go.

// active: an agent works on it; review: the agent is done, for the user to
// look at; the last three are finished.
export const JOB_STATES = [
  'todo',
  'active',
  'review',
  'done',
  'failed',
  'abandoned',
] as const
export type JobState = (typeof JOB_STATES)[number]

// What the job's agent does now. gone: the pane no longer runs it;
// unknown: it could not be read; absent for a job without an agent.
export type JobLiveStatus =
  'working' | 'blocked' | 'background' | 'idle' | 'gone' | 'unknown'

export interface JobLive {
  status?: JobLiveStatus
  paneId?: string
  ref?: string
  // A turn ended that the orchestrator has not read
  unread?: boolean
  // What a working agent only waits for ("1 background agent")
  background?: string
  lastTs?: string
  // The pane's folder now (full clients only) and its git branch as the
  // overview last read it
  dir?: string
  branch?: string
  // The job has a worktree and its agent's pane is in another folder now:
  // its branch and folder are the pane's (full clients only)
  outsideWorktree?: boolean
}

// The agent a job was given to, pinned by its process
export interface JobAgent {
  key: string
  paneId: string
  kind: string
  groupId?: string
  ref?: string
  pid?: number
  start?: string
  session?: string
}

// The git worktree made for the job, as the server's own list named it
export interface JobWorktree {
  branch: string
  base?: string
  dir: string
  groupId?: string
  // The newest setup run in it, its state only
  setup?: SetupRunRef
}

// What the last termote agents diff --stat of the job's pane counted
export interface JobDiff {
  commits: number
  files: number
  head?: string
  at: string
}

// One dialog the orchestrator answered under a grant
export interface GrantUse {
  at: string
  command?: string
  path?: string
}

export type GrantKind = 'bash' | 'edit' | 'ci' | 'review'

// The user's leave for the orchestrator to answer one narrow kind of
// permission dialog of the job's agent: a command that starts with prefix
// (bash), or a file edit under dir (edit). expires is RFC 3339.
export interface JobGrant {
  id: string
  job?: string
  agent: JobAgent
  dir?: string
  kind: GrantKind
  prefix?: string
  created: string
  expires: string
  revoked?: string
  uses?: GrantUse[]
  // A review grant's review apps (GitHub logins) whose reviews count
  bots?: string[]
}

// One review of a pull request, made at its head commit, that asks for
// changes or comments. trusted: its author has a say in the repository.
// author: a GitHub login in a narrow charset, never sent to the agent
export interface JobReview {
  id: string
  state: 'changes_requested' | 'commented'
  trusted: boolean
  author: string
}

// One pull request of a job, as the server's gh read it last
export interface JobPR {
  number: number
  repo: string
  state: 'open' | 'merged' | 'closed'
  draft?: boolean
  checks?: 'pending' | 'pass' | 'fail' | 'none'
  // The failed checks' names
  failing?: string[]
  failRun?: number
  head?: string
  // Checked by the server against the pull request's repo
  url?: string
  // Attached by number, not found by the branch
  pinned?: boolean
  // Its head is not the job's pushed repo: never sent on its own
  foreign?: boolean
  // Its reviews at the head commit, newest first
  reviews?: JobReview[]
  // The issues of repo it closes when merged, by number
  closes?: number[]
}

// The GitHub issue a job was made from, as the server read it with the
// user's gh. repo is host/owner/name; title is the issue's, cleaned, never
// sent to an agent; trusted: its author is an owner, member or collaborator
export interface JobIssue {
  repo: string
  number: number
  url: string
  author?: string
  trusted?: boolean
  state: 'open' | 'closed'
  title?: string
}

// An open issue a job can be made from (listJobIssues)
export interface JobIssueItem {
  number: number
  title: string
  author?: string
  trusted?: boolean
  updated?: string
}

// The ci_* code of the last failed read
export type JobCIError =
  'ci_gh_missing' | 'ci_gh_auth' | 'ci_no_repo' | 'ci_failed'

// What the server knows of a job's pull requests (full clients)
export interface JobCI {
  repo?: string
  push?: string
  branch?: string
  pins?: number[]
  // Pull requests of the branch the user detached
  excluded?: number[]
  prs?: JobPR[]
  error?: JobCIError
  notified?: string
  // The failing set last sent to the agent
  sent?: string
  // The reviews last pushed and last sent to the agent (keys)
  reviewNotified?: string
  reviewSent?: string
}

// What a card shows of the pull requests, worked out by the server for
// every client. worst: fail, pending, open, draft or merged (all merged or
// closed)
export interface JobCISummary {
  worst?: 'fail' | 'pending' | 'open' | 'draft' | 'merged'
  count: number
  allMerged?: boolean
  numbers?: number[]
}

// One line of a job's history: created, started, sent, read, answered,
// delegated, state, agent, note, grant, revoked, pr, ci, ci_sent...
export interface JobEvent {
  at: string
  kind: string
  text?: string
}

// A job's priority as stored: normal is absent. JOB_PRIORITIES are the
// choices a client sends, normal included.
export type JobPriority = 'high' | 'low'
export const JOB_PRIORITIES = ['high', 'normal', 'low'] as const
export type JobPriorityChoice = (typeof JOB_PRIORITIES)[number]

// The job fields a server reads from a client beyond the first ones
// (jobFields): an older one lacks them, and their editors are hidden.
export type JobField =
  | 'priority'
  | 'after'
  | 'workspace'
  | 'issue'
  // A run that goes on from checked jobs, and several approved at once
  | 'afterCheck'
const JOB_FIELDS: readonly string[] = [
  'priority',
  'after',
  'workspace',
  'issue',
  'afterCheck',
]

// A job as the server lists it. A view-only client gets id, title, state,
// branch, live, updated, priority, after, waitsOn, waitsOnFailed and
// workspace only. updated is sent back as read with a change or a delete.
export interface Job {
  id: string
  title: string
  state: JobState
  updated: string
  live: JobLive
  // The list left out prompt and note: unchanged since the read whose
  // keptThrough was sent (fetchJobs)
  kept?: boolean
  // The worktree's branch (view-only clients)
  branch?: string
  prompt?: string
  note?: string
  // Who made the job and who started it last: a pane's activity key, pwa,
  // machine, cli or another Termote's origin:<instance id> (full clients)
  createdBy?: string
  startedBy?: string
  // The panes here that started (first) and made it, as the server found
  // them now (full clients; none from an older server)
  owners?: JobOwner[]
  // The workspace (group id) the job belongs to; workspaceNow: the one it
  // is in now when the server found it again under another id
  workspace?: string
  workspaceNow?: string
  // The main checkout of the workspace's repository
  repo?: string
  // The GitHub issue it was made from (full clients)
  issue?: JobIssue
  // The sentence about the issue its agent gets first (full clients)
  issueLine?: string
  priority?: JobPriority
  // The jobs it waits on (ids), as set
  after?: string[]
  // Of after, the jobs not done yet, and of those the failed or abandoned
  // ones (computed by the server). Never called blocked: that is an agent
  // waiting on a dialog
  waitsOn?: string[]
  waitsOnFailed?: string[]
  // Why a job to do cannot start now (a server since review asks):
  // waits_on, open_ask, not_todo, has_agent, dispatching (Termote is
  // starting its agent); absent when it can. openAsks:
  // the ids of the open asks about it
  blockedBy?: string
  // What Termote waits for before it starts the job on its own, by the job
  // it waits on ('' for one removed since)
  autoWaits?: JobAutoWait[]
  openAsks?: string[]
  // To do and waits on nothing (full clients)
  ready?: boolean
  agent?: JobAgent
  worktree?: JobWorktree
  readTs?: string
  readConv?: string
  reported?: string
  diff?: JobDiff
  // The pull requests (full clients only)
  ci?: JobCI
  // What the card shows of them (every client)
  ciSummary?: JobCISummary
  // When they were last read or tried (full clients)
  ciChecked?: string
  grants?: JobGrant[]
  events?: JobEvent[]
  created?: string
  // A cleanup the orchestrator asked for, refused over other tabs of the
  // worktree's workspace (idle shells) or ignored .env files not the same
  // in the main checkout: the tabs and the files' names, for the user to
  // confirm (full clients; kept in the server's memory only)
  envConfirm?: JobEnvConfirm
  // What a job in review or finished left, for the user to clean up here
  // (full clients of a server that takes it): its agent's tab, or the shell
  // it left, and whether the worktree it made is still there
  cleanup?: JobCleanup
  // The teardown run before the job's worktree was removed, its state only
  teardown?: SetupRunRef
  // The worktree's setup run (view-only clients, which get no worktree)
  setup?: SetupRunRef
  // How Termote starts it on its own, how that stands now, and what it did
  // so far (full clients of a server since the dispatcher)
  run?: JobRun
  runView?: JobRunView
  dispatch?: JobDispatch
  // How the check of a run with check goes (job_check.go), and whether the
  // server judges the agent's turns now: one that ended is not yet the
  // user's to read
  check?: JobCheck
  checkPending?: boolean
}

// The check of a job: its state (absent: it waits for the agent to be done),
// the messages sent to the agent, the newest run (its log) and the commit it
// ran on, and why it did not pass or stopped. waiting: since when a running
// one waits for a slot of termote gate, none of its commands run yet
export interface JobCheck {
  state?: 'running' | 'passed' | 'failed' | 'stopped'
  waiting?: string
  rounds?: number
  runId?: string
  head?: string
  at?: string
  error?: string
}

// How Termote starts a job's agent on its own once the user approved it
// (full clients of a server since the dispatcher): the agent's kind, its
// permission mode ('' or absent: its default), the worktree it makes and
// whether that runs the workspace's setup. approval: who approved it and
// the digest approved
export interface JobRun {
  kind: string
  mode?: string
  worktree?: { branch: string; base?: string }
  setup?: 'full' | 'none'
  // Run the repository's check commands once the agent is done
  check?: boolean
  // Go on from the work of the jobs it waits on once their check passed
  afterCheck?: boolean
  // The commits of the jobs it waited on that were removed since: it goes on
  // from their work too
  afterHeads?: string[]
  approval?: { by: string; at: string; digest: string; checkSum?: string }
  approvedFrom?: { source: string; id: string }
}

// done and failed: the job to be done, or it failed; check and check_failed:
// its check to pass, or it did not; user: the user to let it go on; merge:
// its branch to be merged
export interface JobAutoWait {
  job: string
  reason: string
}

export interface JobRefusal {
  id: string
  code: string
}

const isJobRefusal = (r: unknown): r is JobRefusal =>
  typeof (r as JobRefusal | null)?.id === 'string' &&
  typeof (r as JobRefusal).code === 'string'

// The run as the server judges it now: approved (the approval holds for the
// job as it is), the digest an approval names, a kind it cannot start or
// resume, a mode that loosens the agent's permissions, and the code of what
// keeps it from an approval or a start (run_prompt, run_no_repo...)
export interface JobRunView {
  approved: boolean
  digest?: string
  // Its approval was for one start (a mode that loosens), made already
  used?: boolean
  // Its approval ended since, for a change to it or to what it waits on
  changed?: boolean
  // Where a run without a worktree would start now, which an approval names
  // (none while it cannot be told); approvedFolder: the one its approval
  // names, when that is another
  folder?: string
  approvedFolder?: string
  // The code of what an approved run waits for before it can start: its
  // workspace or its folder (server/job_start_wait.go)
  waits?: string
  unsupported?: boolean
  noResume?: boolean
  loosens?: boolean
  blocked?: string
  // Termote's own text it gives the agent besides the prompt, outside the
  // approval: the text, its version, and how it goes (system, prefix or
  // skipped_slash)
  preamble?: string
  preambleV?: number
  preambleVia?: string
  // The repository's check commands now, their timeout (minutes) and the
  // digest an approval of a run with check names; absent when it has none
  checkCommands?: string[]
  checkTimeout?: number
  checkSum?: string
}

// What Termote did starting the job's agent: a start under way (lease, its
// step), the failures in a row, failed for good (until the user retries),
// the last failure's code, and the prompt still to send
export interface JobDispatch {
  lease?: { at: string; step: string }
  fails?: number
  failed?: boolean
  error?: string
  // With error tab_left or worktree_left: the code of what failed before
  cause?: string
  prompt?: boolean
  // How the preamble went: system (as the agent's instructions), prefix or
  // skipped_slash
  preamble?: string
  // The worktree the start made: the commit it is from, and the job whose
  // work that is (from), for a run with afterCheck
  tree?: { base?: string; from?: string }
}

// The dispatcher's settings (off by default) and its gate now: open, or why
// it is closed (off, unmeasured, cpu, memory, working, plan), with what was
// read
export interface DispatchSettings {
  enabled: boolean
  maxWorking: number
  cpuPercent: number
  memPercent: number
  planPercent: number
}

export interface DispatchGate {
  enabled: boolean
  open: boolean
  reason?: string
  cpu?: number
  mem?: number
  working: number
  plan?: number
  planStale?: boolean
  planUnknown?: boolean
}

export interface DispatchState {
  settings: DispatchSettings
  gate: DispatchGate
  canGrant: boolean
}

// A pane that started or made a job: running while that pane runs an
// agent, else gone (no pane)
export interface JobOwner {
  role: 'started' | 'created'
  status: 'running' | 'gone'
  paneId?: string
  ref?: string
}

// A job on a machine that a pane here made or started, from this server's
// index; the server asks the machine nothing, so the job may be finished
export interface RemoteOwned {
  machine: string
  machineLabel: string
  job: string
  owner: JobOwner
}

export interface JobEnvConfirm {
  // Names this request to the confirm: another may take its place. Absent
  // from a server before the user's own cleanup
  id?: string
  files: string[]
  // Absent from a server before the tabs' confirm
  tabs?: JobFinishTab[]
  at: string
  // The user started this cleanup here, not the orchestrator
  user?: boolean
}

// key: the tab's own (MuxTab.key), absent from an older server
export interface JobCleanup {
  tab?: { key?: string; name: string; group: string }
  worktree?: boolean
  // The tab is in a worktree the job did not make, which stays. Absent from
  // an older server
  worktreeLeft?: boolean
}

// A tab the cleanup closes besides the job's: key is what the confirm
// names (the backend's tab key, its id when it has none)
export interface JobFinishTab {
  id: string
  key: string
  name: string
}

export interface JobList {
  jobs: Job[]
  // A newer Termote saved them, or this device is view-only: nothing can
  // change them here
  readOnly: boolean
  serverNow: string
  // This browser may give and end grants: signed in with the password or a
  // full paired device (never without sign-in, nor with Basic auth)
  canGrant: boolean
  // The server follows the jobs' pull requests (never in a container)
  ciAvailable: boolean
  // The fields beyond the first ones this server takes (none from an older
  // one)
  jobFields: JobField[]
  // How long a finished job not changed is kept (ms), and how many jobs the
  // ledger holds; null from an older server or over a ledger a newer one
  // wrote, which is never pruned here
  finishedKeepMs: number | null
  jobsMax: number | null
  // The machines' jobs the panes here own (full clients; none from an
  // older server or a view-only read)
  remoteOwned: RemoteOwned[]
  // Sent back with the next read, the jobs not changed since come without
  // their prompt and note; '' from an older server, a view-only
  // read or a ledger a newer Termote wrote
  keptThrough: string
  // Sent back with the next read, the server answers only unchanged while
  // the list it would send is this one; '' from an older server
  listHash: string
  // The list is the one listHash named: jobs and the other fields are
  // empty, only serverNow and listHash are read
  unchanged: boolean
}

// A count the server sent, when it is one: finite and above zero
function positive(v: unknown): number | null {
  return typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : null
}

// A job id as the server makes it (newTemplateID): 16 hex digits. Another
// machine's jobs come through the proxy as that machine wrote them, and an
// id goes into the line Copy ID puts on the clipboard and into request
// paths, so a job with any other id is never taken.
const JOB_ID = /^[0-9a-f]{16}$/

function isJob(v: unknown): v is Job {
  return (
    typeof v === 'object' &&
    v !== null &&
    typeof (v as { id?: unknown }).id === 'string' &&
    JOB_ID.test((v as { id: string }).id)
  )
}

// The owner the server sent, when it is one; through Machines the list is
// the machine's JSON, so anything else is dropped
function jobOwner(v: unknown): JobOwner | null {
  if (typeof v !== 'object' || v === null) return null
  const o = v as Record<string, unknown>
  if (o.role !== 'started' && o.role !== 'created') return null
  if (o.status !== 'running' && o.status !== 'gone') return null
  const owner: JobOwner = { role: o.role, status: o.status }
  if (typeof o.paneId === 'string' && o.paneId) owner.paneId = o.paneId
  if (typeof o.ref === 'string' && o.ref) owner.ref = o.ref
  return owner
}

// j with only the owners that are ones
function withOwners(j: Job): Job {
  if (j.owners === undefined) return j
  const owners = Array.isArray(j.owners)
    ? j.owners.map(jobOwner).filter((o): o is JobOwner => o !== null)
    : []
  return { ...j, owners }
}

function remoteOwnedRow(v: unknown): RemoteOwned | null {
  if (typeof v !== 'object' || v === null) return null
  const r = v as Record<string, unknown>
  const owner = jobOwner(r.owner)
  if (
    !owner ||
    typeof r.machine !== 'string' ||
    typeof r.job !== 'string' ||
    !JOB_ID.test(r.job)
  )
    return null
  return {
    machine: r.machine,
    machineLabel: typeof r.machineLabel === 'string' ? r.machineLabel : '',
    job: r.job,
    owner,
  }
}

// The job a reply carries; throws when it is not one
function replyJob(v: unknown): Job {
  if (!isJob(v)) throw new Error('job reply without a valid job')
  return withOwners(v)
}

async function jobRequest(
  url: string,
  method: string,
  body?: unknown,
): Promise<{ job: Job }> {
  const reply = await (await templateRequest(url, method, body)).json()
  return { job: replyJob(reply?.job) }
}

// Every job, finished ones too. Throws RequestError (jobs_unavailable).
export async function fetchJobs(
  keptThrough = '',
  listHash = '',
): Promise<JobList> {
  const kept = keptThrough
    ? `&keptThrough=${encodeURIComponent(keptThrough)}`
    : ''
  const hash = listHash ? `&listHash=${encodeURIComponent(listHash)}` : ''
  const res = await fetch(`${apiBase()}/jobs?all=1${kept}${hash}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return {
    jobs: Array.isArray(body.jobs)
      ? body.jobs.filter(isJob).map(withOwners)
      : [],
    readOnly: body.readOnly === true,
    serverNow: typeof body.serverNow === 'string' ? body.serverNow : '',
    canGrant: body.canGrant === true,
    ciAvailable: body.ciAvailable === true,
    jobFields: Array.isArray(body.jobFields)
      ? body.jobFields.filter(
          (f: unknown): f is JobField =>
            typeof f === 'string' && JOB_FIELDS.includes(f),
        )
      : [],
    finishedKeepMs:
      positive(body.finishedKeepSeconds) === null
        ? null
        : body.finishedKeepSeconds * 1000,
    jobsMax: positive(body.jobsMax),
    remoteOwned: Array.isArray(body.remoteOwned)
      ? body.remoteOwned
          .map(remoteOwnedRow)
          .filter((r: RemoteOwned | null): r is RemoteOwned => r !== null)
      : [],
    keptThrough: typeof body.keptThrough === 'string' ? body.keptThrough : '',
    listHash: typeof body.listHash === 'string' ? body.listHash : '',
    // Only an answer to the hash sent: an unchanged naming another list
    // is read as an empty one
    unchanged:
      body.unchanged === true && listHash !== '' && body.listHash === listHash,
  }
}

// A run as a change names it: whole, with its worktree's branch and base
// beside the rest; check left out when off (an older server refuses it)
export interface JobRunChange {
  kind: string
  mode?: string
  branch?: string
  base?: string
  setup?: 'full' | 'none'
  check?: boolean
  afterCheck?: boolean
}

// What a job's priority, dependencies and workspace are set to: priority
// normal clears it, after replaces the whole list (20 at most), workspace
// '' clears it.
export interface JobOrderChange {
  priority?: JobPriorityChoice
  after?: string[]
  workspace?: string
}

// Adds a todo job, for the orchestrator to take up (termote agents start
// --job). issue: an issue of the workspace's repository, read by the server;
// the title may then be left out (the server names the job after it).
// Throws RequestError (job_invalid, too_many_jobs, newer_format, busy,
// job_cycle, job_after_missing, job_workspace_unknown, issue_not_found,
// issue_is_pr, ci_*).
export async function createJob(
  j: {
    title?: string
    prompt?: string
    note?: string
    issue?: number
  } & JobOrderChange,
): Promise<Job> {
  return (await jobRequest(`${apiBase()}/jobs`, 'POST', j)).job
}

// Changes the job as it was when updated was read. pane: the pane whose
// agent takes it over (job_no_agent when none runs there), which ends every
// grant of the job. Throws RequestError: job_conflict carries the job as it
// is now, job_not_found when it was removed, job_workspace_bound for a
// job with an agent or a worktree given another workspace, and
// job_issue_bound for one given or cleared an issue (null clears it).
export async function updateJob(
  id: string,
  change: JobOrderChange & {
    issue?: number | null
    title?: string
    prompt?: string
    note?: string
    state?: JobState
    pane?: string
    run?: JobRunChange
    // Pull requests attached and detached by number
    addPrs?: number[]
    removePrs?: number[]
    updated: string
  },
): Promise<Job> {
  return (
    await jobRequest(
      `${apiBase()}/jobs/${encodeURIComponent(id)}`,
      'PATCH',
      change,
    )
  ).job
}

// The open issues of a workspace's repository, the newest first, or those
// q finds (a number, or words); at most 30. repo is host/owner/name. Throws
// RequestError (issue_bad_query, issue_not_found, busy, ci_*).
export async function listJobIssues(
  workspace: string,
  q = '',
  signal?: AbortSignal,
): Promise<{ repo: string; issues: JobIssueItem[] }> {
  const query = new URLSearchParams({ workspace })
  if (q) query.set('q', q)
  const res = await fetch(`${apiBase()}/jobs/issues?${query}`, {
    // The picker's own, which it aborts when the query changes
    signal: signal ?? AbortSignal.timeout(CI_REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return {
    repo: typeof body.repo === 'string' ? body.repo : '',
    issues: Array.isArray(body.issues) ? body.issues.filter(isIssueItem) : [],
  }
}

function isIssueItem(v: unknown): v is JobIssueItem {
  const i = v as JobIssueItem | null
  return (
    typeof i === 'object' &&
    i !== null &&
    Number.isInteger(i.number) &&
    i.number > 0 &&
    typeof i.title === 'string'
  )
}

// Removes the job as it was when updated was read (job_conflict otherwise).
export async function deleteJob(id: string, updated: string): Promise<void> {
  const q = new URLSearchParams({ updated })
  await templateRequest(
    `${apiBase()}/jobs/${encodeURIComponent(id)}?${q}`,
    'DELETE',
  )
}

// Gives the job's running agent leave to have one kind of dialog answered
// for it, for minutes (1 to 1440, a day when absent). Throws RequestError
// (grant_invalid, job_invalid, grant_pwa_only).
export async function createGrant(
  id: string,
  g: { kind: GrantKind; prefix?: string; minutes?: number },
): Promise<Job> {
  return (
    await jobRequest(
      `${apiBase()}/jobs/${encodeURIComponent(id)}/grants`,
      'POST',
      g,
    )
  ).job
}

// Reads the job's pull requests again (refresh), answered once that read
// ended, its ci_* error on the job; or sends their failed checks to the
// job's agent (send), or the number of their reviews (send_review), queued
// when the agent was working. Throws RequestError (ci_nothing_failed,
// review_nothing_new, job_no_agent, ci_unavailable, ci_busy,
// input_has_draft...).
export type JobCIAction = 'refresh' | 'send' | 'send_review'

export async function jobCI(
  id: string,
  action: JobCIAction,
): Promise<{ job: Job; queued: boolean }> {
  const res = await fetch(`${apiBase()}/jobs/${encodeURIComponent(id)}/ci`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action }),
    // A send waits for the pane and pastes, as a message does (no limit
    // here: the server's own bounds it); a refresh's read is bounded
    signal:
      action === 'refresh'
        ? AbortSignal.timeout(CI_REQUEST_TIMEOUT_MS)
        : undefined,
  })
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return { job: replyJob(body.job), queued: body.queued === true }
}

// A refresh runs several gh calls on the server (90 s at most there)
export const CI_REQUEST_TIMEOUT_MS = 100_000

// Ends a grant at once. Throws RequestError (grant_not_found,
// grant_pwa_only).
export async function revokeGrant(id: string, grantId: string): Promise<Job> {
  return (
    await jobRequest(
      `${apiBase()}/jobs/${encodeURIComponent(id)}/grants/${encodeURIComponent(grantId)}`,
      'DELETE',
    )
  ).job
}

// The user's yes to the cleanup the orchestrator asked for, the job's
// ignored .env files named in files deleted and the tabs whose keys are in
// tabs closed with its worktree (both as envConfirm listed them). Answered once the cleanup ran, which waits on the
// agent's pane and the worktree (about 100 s at most on the server), after
// the repository's teardown: teardownMs is how much longer that may take.
// Throws RequestError (finish_env_changed, finish_env_none,
// finish_env_pwa_only, finish_worktree_env when another file appeared,
// job_conflict, and any refusal of the cleanup itself).
export async function confirmFinishEnv(
  id: string,
  updated: string,
  files: string[],
  tabs: string[] = [],
  teardownMs = 0,
  // The request the user was shown (envConfirm.id)
  requestId?: string,
): Promise<{ job: Job; worktreeRemoved: boolean; saved: boolean }> {
  const res = await fetch(
    `${apiBase()}/jobs/${encodeURIComponent(id)}/finish/env`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ updated, files, tabs, id: requestId }),
      signal: AbortSignal.timeout(
        FINISH_REQUEST_TIMEOUT_MS + Math.max(0, teardownMs),
      ),
    },
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return {
    job: replyJob(body.job),
    worktreeRemoved: body.worktreeRemoved === true,
    saved: body.jobUpdated !== false,
  }
}

// The user's own cleanup of a job: closes its agent's tab (close), removes
// the worktree it made (removeWorktree), and a job in review is done.
// readTs: the time of the agent's last answer the user was shown, a newer
// one refuses (finish_new_turn), as an agent that left since does
// (finish_agent_left). saved: false when the server could not save the job as
// done after it. Waits as confirmFinishEnv. Throws
// RequestError (finish_worktree_env and finish_tabs_open wait for
// confirmFinishEnv; finish_other_job, finish_user_pwa_only, job_conflict and
// any refusal of the cleanup itself).
export async function finishJobByUser(
  id: string,
  what: {
    updated: string
    close: boolean
    removeWorktree: boolean
    // The agent was in its pane, and the time of its last answer shown
    agent: boolean
    readTs: string
  },
  teardownMs = 0,
): Promise<{ job: Job; saved: boolean }> {
  const res = await fetch(
    `${apiBase()}/jobs/${encodeURIComponent(id)}/finish/user`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(what),
      signal: AbortSignal.timeout(
        FINISH_REQUEST_TIMEOUT_MS + Math.max(0, teardownMs),
      ),
    },
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return { job: replyJob(body.job), saved: body.jobUpdated !== false }
}

// Above the server's worst case for a cleanup, its teardown aside, as
// agentsFinishTimeout (server/cli_agents_finish.go): given up sooner, the
// server would go on closing and removing with nobody told
export const FINISH_REQUEST_TIMEOUT_MS = 300_000

// The user's approval of job id's run as read (digest; checkSum names the
// check commands shown, for a run with check; after the jobs it waits on, for
// one with afterCheck; folder where one without a worktree starts), or a start again after
// Termote gave up (retry), on the server the page works on. Throws
// RequestError (run_changed, client_too_old, check_missing, run_user_only,
// run_unsupported, run_prompt, run_no_repo, run_remote, run_bound,
// run_none, job_conflict).
export async function jobRunAction(
  id: string,
  op: 'approve' | 'retry',
  updated: string,
  digest = '',
  checkSum?: string,
  after?: string[],
  folder?: string,
): Promise<Job> {
  return (
    await jobRequest(
      `${apiBase()}/jobs/${encodeURIComponent(id)}/run/${op}`,
      'POST',
      op === 'approve'
        ? { updated, ...runRead(digest, checkSum, after, folder) }
        : { updated },
    )
  ).job
}

// What an approval names of a run as read. shown: the parts beyond the first
// ones the page showed; the server approves no part a page did not
const runRead = (
  digest: string,
  checkSum?: string,
  after?: string[],
  folder?: string,
) => {
  const shown = [
    ...(checkSum ? ['check'] : []),
    ...(after ? ['afterCheck'] : []),
    ...(folder ? ['folder'] : []),
  ]
  return {
    digest,
    ...(shown.length > 0 ? { shown } : {}),
    ...(checkSum ? { checkSum } : {}),
    ...(after ? { after } : {}),
    ...(folder ? { folder } : {}),
  }
}

// The most jobs one request approves (maxRunsApprove)
export const RUNS_APPROVE_MOST = 20

// The user's approval of the runs of jobs, all or none, each as read.
// Throws RequestError: runs_refused says which cannot be (refused).
export async function approveJobRuns(jobs: readonly Job[]): Promise<Job[]> {
  const reply = await (
    await templateRequest(`${apiBase()}/jobs/runs/approve`, 'POST', {
      jobs: jobs.map((j) => ({
        id: j.id,
        updated: j.updated,
        ...runRead(
          j.runView?.digest ?? '',
          j.run?.check ? j.runView?.checkSum : undefined,
          j.run?.afterCheck ? (j.after ?? []) : undefined,
          j.runView?.folder,
        ),
      })),
    })
  ).json()
  return Array.isArray(reply?.jobs) ? reply.jobs.map(replyJob) : []
}

// The dispatcher's settings and gate, of the server the page works on.
// Throws RequestError (jobs_unavailable).
export async function fetchDispatch(): Promise<DispatchState> {
  const res = await fetch(`${apiBase()}/dispatch`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return (await res.json()) as DispatchState
}

// Saves the dispatcher's settings: a signed-in browser only. was: the
// settings the user saw; others since are kept and told (dispatch_changed).
// Throws RequestError (dispatch_invalid, dispatch_changed, run_user_only).
export async function saveDispatch(
  settings: DispatchSettings,
  was: DispatchSettings,
): Promise<DispatchState> {
  const res = await fetch(`${apiBase()}/dispatch`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...settings, was }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res)
  return (await res.json()) as DispatchState
}

// A schedule's run, as a client edits it: the agent, its permission mode
// (none: its default), the worktree a run makes (a branch name the server
// adds the run's time to, and the ref it starts from) and whether the
// worktree setup runs
export interface ScheduleRun {
  kind: string
  mode?: string
  branch?: string
  base?: string
  setup?: 'full' | 'none'
}

// Why a run did not start: the machine slept or the server was off (late),
// no workspace of its repository was open, or its job could not be made
export type ScheduleMissedReason = 'late' | 'repo_closed' | 'failed'

export interface ScheduleMissed {
  at: string
  count: number
  reason: ScheduleMissedReason
}

export interface ScheduleJobRef {
  id: string
  title: string
  state: JobState
}

// A schedule as a full client reads it (server/schedule_routes.go): its
// repository's folder name (repoLabel), its main checkout, where a run
// without a worktree works (none from an older Termote), and the workspace
// open on it (none while no workspace of it is open). checkoutClosed: its
// runs work in checkout, and only other worktrees of the repository are open
export interface Schedule {
  id: string
  title: string
  cron: string
  timezone: string
  repoLabel: string
  checkout?: string
  checkoutClosed?: boolean
  workspace?: string
  // Every workspace open on its repository, when there are several
  workspaces?: string[]
  prompt: string
  run: ScheduleRun
  keep: number
  enabled: boolean
  // The approval holds for the schedule as it is
  approved: boolean
  // Its mode loosens the agent's permissions
  loosens?: boolean
  // This server cannot start its agent on its own
  unsupported?: boolean
  // When it is due next (RFC 3339); none while it is off
  next?: string
  lastFire?: string
  missed?: ScheduleMissed
  // A run is to do or under way: the next one is skipped
  busy?: boolean
  // Its jobs in the ledger, newest first
  jobs: ScheduleJobRef[]
  // The finished ones past the newest keep, to clean up
  stale?: string[]
  updated: string
}

// A schedule an agent proposed, for the user to edit and save
export interface ScheduleProposal {
  id: string
  title: string
  cron: string
  timezone: string
  workspace: string
  repoLabel?: string
  prompt: string
  run: ScheduleRun
  keep?: number
  created: string
  expires: string
  // Another Termote's agent proposed it, over the bridge: origin:<its
  // instance>, or origin when it did not name itself
  from?: string
}

export interface ScheduleList {
  schedules: Schedule[]
  proposals: ScheduleProposal[]
  // A newer Termote saved them: nothing can be changed
  readOnly: boolean
  // This browser may save a schedule and run a missed one (signed in to
  // the server the page came from)
  canGrant: boolean
  // Termote's preamble for the jobs a run makes (<job> for each job's id),
  // its version and the agents that take it as their instructions
  preamble?: { text: string; v: number; system: string[] }
  // The main checkout of each open workspace's repository, by workspace:
  // where a run without a worktree works
  checkouts?: Record<string, string>
}

export interface ScheduleInput {
  title: string
  cron: string
  timezone: string
  workspace: string
  prompt: string
  run: ScheduleRun
  keep?: number
  enabled?: boolean
}

// The schedules are the open machine's, else this server's
const schedulesPath = () => `${apiBase()}/schedules`
const schedulePath = (id: string) =>
  `${schedulesPath()}/${encodeURIComponent(id)}`

// How long a schedule's save waits: over a machine, this server may first
// have to open the SSH connection, for up to 10 s
const MACHINE_SAVE_TIMEOUT_MS = 30_000
const scheduleSaveTimeout = () =>
  currentMachine() ? MACHINE_SAVE_TIMEOUT_MS : REQUEST_TIMEOUT_MS

// The schedules and the proposals waiting. Throws RequestError
// (schedules_unavailable; a 404 from an older Termote; view_only).
export async function fetchSchedules(): Promise<ScheduleList> {
  const res = await fetch(schedulesPath(), {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return {
    schedules: Array.isArray(body?.schedules)
      ? (body.schedules.filter(isRecord) as unknown as Schedule[]).map((s) => ({
          ...s,
          jobs: Array.isArray(s.jobs) ? s.jobs : [],
        }))
      : [],
    proposals: Array.isArray(body?.proposals)
      ? (body.proposals.filter(isRecord) as unknown as ScheduleProposal[])
      : [],
    readOnly: body?.readOnly === true,
    canGrant: body?.canGrant === true,
    preamble: schedulePreamble(body?.preamble),
    checkouts: checkoutsOf(body?.checkouts),
  }
}

// The checkouts of a list, when the server sent them
function checkoutsOf(v: unknown): ScheduleList['checkouts'] {
  if (!isRecord(v)) return undefined
  return Object.fromEntries(
    Object.entries(v).filter(
      (e): e is [string, string] => typeof e[1] === 'string',
    ),
  )
}

// The preamble of a schedule list, when the server sent a well-formed one
function schedulePreamble(v: unknown): ScheduleList['preamble'] {
  if (!isRecord(v) || typeof v.text !== 'string' || typeof v.v !== 'number')
    return undefined
  const system = Array.isArray(v.system)
    ? v.system.filter((k): k is string => typeof k === 'string')
    : []
  return { text: v.text, v: v.v, system }
}

// Saves a new schedule, which approves it; proposal: the proposal it
// applies, which the server drops; id: the same create sent again under it
// answers the schedule the first one made. Throws RequestError (run_user_only,
// schedule_invalid, schedule_no_repo, too_many_schedules...).
export async function createSchedule(
  input: ScheduleInput & { id: string; proposal?: string },
): Promise<Schedule> {
  const res = await templateRequest(
    schedulesPath(),
    'POST',
    input,
    scheduleSaveTimeout(),
  )
  return (await res.json()).schedule
}

// Changes schedule id as read at updated, approving it again. Throws
// RequestError (schedule_changed, schedule_not_found...).
export async function updateSchedule(
  id: string,
  input: ScheduleInput & { updated: string },
): Promise<Schedule> {
  const res = await templateRequest(
    schedulePath(id),
    'PUT',
    input,
    scheduleSaveTimeout(),
  )
  return (await res.json()).schedule
}

// Removes schedule id as read at updated; its jobs stay. Throws
// RequestError (schedule_changed, schedule_not_found).
export async function deleteSchedule(
  id: string,
  updated: string,
): Promise<void> {
  const q = new URLSearchParams({ updated })
  await templateRequest(`${schedulePath(id)}?${q}`, 'DELETE')
}

// Runs schedule id's missed run now, or drops it: seen, the missed entry
// as the user saw it (one changed since is refused, schedule_changed).
// Throws RequestError (schedule_no_missed, schedule_repo_closed,
// schedule_overlap, schedule_run_pending, run_none,
// run_user_only).
export async function scheduleMissedAction(
  id: string,
  action: 'run' | 'skip',
  seen: ScheduleMissed,
): Promise<{ schedule: Schedule; job?: string }> {
  const res = await templateRequest(`${schedulePath(id)}/missed`, 'POST', {
    action,
    at: seen.at,
    count: seen.count,
  })
  return res.json()
}

// The next times cron is due in timezone (RFC 3339 with the zone's
// offset). Throws RequestError: schedule_invalid carries the server's own
// sentence on what is wrong (a safe text, meant to be shown).
export async function previewSchedule(
  cron: string,
  timezone: string,
  signal?: AbortSignal,
): Promise<string[]> {
  const q = new URLSearchParams({ cron, timezone })
  const res = await fetch(`${apiBase()}/schedule-preview?${q}`, {
    signal: signal ?? AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return Array.isArray(body?.next)
    ? body.next.filter((t: unknown) => typeof t === 'string')
    : []
}

// Dismisses an agent's proposal. Throws RequestError (proposal_gone).
export async function dismissScheduleProposal(id: string): Promise<void> {
  await templateRequest(
    `${apiBase()}/schedule-proposals/${encodeURIComponent(id)}`,
    'DELETE',
  )
}

// A pull request trigger's run, as a schedule's: the agent, its permission
// mode (none: its default; never bypass, nor OpenCode's auto), the worktree
// branch each job's name starts with (its base always the trigger's) and
// whether that runs the workspace's setup
export type PRTriggerRun = ScheduleRun

// An author a trigger takes, or a reviewer it waits for: GitHub's numeric id, which is matched, and the
// login it had when added, which is shown
export interface PRTriggerAuthor {
  id: number
  login: string
  bot?: boolean
  // The GitHub host the id is of
  host?: string
}

// A pull request a trigger made a job for: its latest round, what made it
// (opened, or head: new commits), the head that round is about (12 hex), its
// job (waiting: recorded, not made yet, no workspace of the repository open)
// as the ledger holds it
export interface PRTriggerPR {
  number: number
  event?: 'opened' | 'head'
  round: number
  head: string
  job: string
  waiting?: boolean
  jobTitle?: string
  jobState?: JobState
  // The code of the job's last start, when it failed and the job still waits
  // to start (none from an older Termote)
  startError?: string
}

// A pull request trigger as a full client reads it
// (server/pr_trigger_routes.go): its repository's folder name, its main
// checkout and the workspace open on it, as a schedule's
export interface PRTrigger {
  id: string
  title: string
  repoLabel: string
  checkout?: string
  checkoutClosed?: boolean
  workspace?: string
  // Every workspace open on its repository, when there are several
  workspaces?: string[]
  // The GitHub repository (host/owner/name) the last read was of
  ghRepo?: string
  authors: PRTriggerAuthor[]
  // When there are some, a pull request makes its first job only while one
  // of them is asked to review it (never through a team)
  reviewers: PRTriggerAuthor[]
  // The branch the pull requests it takes go into; each job's worktree is
  // made from it
  base: string
  drafts: boolean
  rereview: boolean
  quietMinutes: number
  maxRounds: number
  prompt: string
  run: PRTriggerRun
  enabled: boolean
  // The approval holds for the trigger as it is
  approved: boolean
  loosens?: boolean
  unsupported?: boolean
  // When its pull requests were last read (RFC 3339), and the code of why
  // the last read failed
  lastPoll?: string
  error?: string
  prs: PRTriggerPR[]
  // Its jobs in the ledger, newest first
  jobs: ScheduleJobRef[]
  updated: string
}

export interface PRTriggerList {
  triggers: PRTrigger[]
  // A newer Termote saved them: nothing can be changed
  readOnly: boolean
  // This browser may save a trigger (signed in to the server the page came
  // from)
  canGrant: boolean
  // Triggers of the older review kind were dropped: the user is told until
  // they dismiss it
  legacyDropped: boolean
  // Termote's preamble for a trigger's jobs, its safety sentence included
  preamble?: ScheduleList['preamble']
  checkouts?: ScheduleList['checkouts']
  // The triggers agents proposed, none saved yet; undefined from an older
  // Termote, which has neither them nor the form's reads below, and when
  // they could not be read
  proposals?: PRTriggerProposal[]
}

// A trigger an agent proposed (termote agents trigger propose), as the form
// takes it: nothing of it runs until the user saves it. Its authors and
// reviewers are the logins the agent wrote, no account read yet.
export interface PRTriggerProposal {
  id: string
  title: string
  // The workspace open on its repository now, '' when none is
  workspace: string
  repoLabel: string
  authors: string[]
  reviewers: string[]
  base: string
  drafts: boolean
  rereview: boolean
  quietMinutes: number
  maxRounds: number
  prompt: string
  run: PRTriggerRun
  // Another Termote's CLI proposed it, over the bridge
  from?: string
  // The pane it was proposed from, named as it was then
  pane?: { ref: string; workspace: string }
  created: string
  expires: string
}

// What the form asks about: the workspace picked, else the repository the
// trigger holds, and the logins typed, the authors' and the reviewers'
export interface PRTriggerLook {
  workspace: string
  trigger?: string
  logins: string[]
  reviewers: string[]
}

// The accounts a look's logins name
export interface PRTriggerLookAccounts {
  authors: PRTriggerAuthor[]
  reviewers: PRTriggerAuthor[]
}

// The Termote asked is older than a trigger's reviewers: it would leave the
// condition out, so nothing was saved, and what it read does not count
export class PRReviewersUnsupported extends RequestError {
  constructor() {
    super(404, '', 'no reviewers')
    this.name = 'PRReviewersUnsupported'
  }
}

export interface PRTriggerCondition extends PRTriggerLook {
  base: string
  drafts: boolean
}

// An open pull request that meets a trigger's conditions: never its title,
// which is its author's text
export interface PRTriggerMatch {
  number: number
  url: string
  author: string
  draft?: boolean
  created: string
}

export interface PRTriggerMatches {
  prs: PRTriggerMatch[]
  // Only the newest open ones were read
  more: boolean
}

// What a client gives for a trigger: authors and reviewers as logins (an '@'
// allowed), read as GitHub ids by the server when saved. The reviewers are
// always said, none as an empty list: left out, the server takes the page for
// one that does not know them, and keeps the trigger's.
export interface PRTriggerInput {
  title: string
  workspace: string
  authors: string[]
  reviewers: string[]
  base: string
  drafts: boolean
  rereview: boolean
  quietMinutes: number
  maxRounds: number
  prompt: string
  run: PRTriggerRun
  enabled?: boolean
  // The accounts the user was shown for authors and reviewers: the save is refused when a
  // login names another one by then (pr_author_changed)
  accounts?: { login: string; id: number; host?: string }[]
}

// The triggers are the open machine's, else this server's, as the schedules
const prTriggersPath = () => `${apiBase()}/pr-triggers`
const prTriggerPath = (id: string) =>
  `${prTriggersPath()}/${encodeURIComponent(id)}`

// A trigger as the server sent it, listed or just saved, its lists checked:
// the server leaves out reviewers when there are none
function readPRTrigger(v: Record<string, unknown>): PRTrigger {
  const list = (x: unknown) => (Array.isArray(x) ? x.filter(isRecord) : [])
  return {
    ...v,
    authors: list(v.authors),
    reviewers: list(v.reviewers),
    prs: list(v.prs),
    jobs: list(v.jobs),
  } as unknown as PRTrigger
}

// The pull request triggers. Throws RequestError (schedules_unavailable; a
// 404 from an older Termote; view_only).
export async function fetchPRTriggers(): Promise<PRTriggerList> {
  const res = await fetch(prTriggersPath(), {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return {
    triggers: Array.isArray(body?.triggers)
      ? body.triggers.filter(isRecord).map(readPRTrigger)
      : [],
    readOnly: body?.readOnly === true,
    canGrant: body?.canGrant === true,
    legacyDropped: body?.legacyDropped === true,
    preamble: schedulePreamble(body?.preamble),
    checkouts: checkoutsOf(body?.checkouts),
    proposals: Array.isArray(body?.proposals)
      ? (body.proposals.filter(isRecord) as unknown as PRTriggerProposal[]).map(
          (p) => ({
            ...p,
            authors: Array.isArray(p.authors)
              ? p.authors.filter((a) => typeof a === 'string')
              : [],
            reviewers: Array.isArray(p.reviewers)
              ? p.reviewers.filter((r) => typeof r === 'string')
              : [],
          }),
        )
      : undefined,
  }
}

// Dismisses an agent's proposal. Throws RequestError (proposal_gone).
export async function dismissPRTriggerProposal(id: string): Promise<void> {
  await templateRequest(
    `${apiBase()}/pr-trigger-proposals/${encodeURIComponent(id)}`,
    'DELETE',
  )
}

const lookQuery = (look: PRTriggerLook) => {
  const q = new URLSearchParams()
  if (look.workspace) q.set('workspace', look.workspace)
  if (look.trigger) q.set('trigger', look.trigger)
  for (const l of look.logins) q.append('login', l)
  for (const r of look.reviewers) q.append('reviewer', r)
  return q
}

// err, or that the Termote asked does not know the reviewers named: a 404
// without a code, for a path it does not have.
const withoutReviewers = (input: { reviewers: string[] }, err: unknown) =>
  input.reviewers.length > 0 &&
  err instanceof RequestError &&
  err.status === 404 &&
  !err.code
    ? new PRReviewersUnsupported()
    : err

// The reviewers' accounts a read answered. An older Termote answers none,
// whatever was asked: refused when some were.
const readReviewers = (
  look: PRTriggerLook,
  list: unknown,
): PRTriggerAuthor[] => {
  if (Array.isArray(list))
    return list.filter(isRecord) as unknown as PRTriggerAuthor[]
  if (look.reviewers.length > 0) throw new PRReviewersUnsupported()
  return []
}

// The GitHub account each of look's logins names now, in their order (id 0:
// none does), read with the server's gh. Throws RequestError (ci_gh_missing,
// ci_busy, schedule_no_repo..., PRReviewersUnsupported).
export async function fetchPRTriggerAccounts(
  look: PRTriggerLook,
): Promise<PRTriggerLookAccounts> {
  const res = await fetch(
    `${apiBase()}/pr-trigger-authors?${lookQuery(look)}`,
    { signal: AbortSignal.timeout(PR_TRIGGER_SAVE_TIMEOUT_MS) },
  )
  if (!res.ok) throw withoutReviewers(look, await requestError(res, true))
  const body = await res.json()
  return {
    authors: Array.isArray(body?.authors) ? body.authors.filter(isRecord) : [],
    reviewers: readReviewers(look, body?.reviewers),
  }
}

// The open pull requests that meet condition now. Throws RequestError, as
// fetchPRTriggerAccounts does (pr_author_unknown too).
export async function fetchPRTriggerMatches(
  condition: PRTriggerCondition,
): Promise<PRTriggerMatches> {
  const q = lookQuery(condition)
  q.set('base', condition.base)
  if (condition.drafts) q.set('drafts', '1')
  const res = await fetch(`${apiBase()}/pr-trigger-matches?${q}`, {
    signal: AbortSignal.timeout(PR_TRIGGER_SAVE_TIMEOUT_MS),
  })
  if (!res.ok) throw withoutReviewers(condition, await requestError(res, true))
  const body = await res.json()
  readReviewers(condition, body?.reviewers)
  return {
    prs: Array.isArray(body?.prs) ? body.prs.filter(isRecord) : [],
    more: body?.more === true,
  }
}

// The default branch of the GitHub repository of workspace's repository, a
// new trigger's base. Throws RequestError (ci_gh_missing, schedule_no_repo...).
export async function fetchPRTriggerDefaultBase(
  workspace: string,
): Promise<string> {
  const q = new URLSearchParams({ workspace })
  const res = await fetch(`${prTriggersPath()}/default-base?${q}`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return typeof body?.base === 'string' ? body.base : ''
}

// Dismisses the note that triggers of the older kind were dropped, for
// every device. Throws RequestError.
export async function dismissLegacyPRTriggers(): Promise<void> {
  await templateRequest(`${prTriggersPath()}/legacy`, 'DELETE')
}

// A trigger's save reads its authors' and reviewers' GitHub accounts, one at a time, for
// up to 60 s on the server (prAuthorResolveMost): the browser waits that
// long and a little more, so a save that ends after 10 s is not called
// failed while the server keeps it.
const PR_TRIGGER_SAVE_TIMEOUT_MS = 75_000

// Sends a trigger held to the accounts shown, to a path of its own when it
// names reviewers: a Termote from before them has no such path, and answers
// a 404 without a code rather than save it without its condition.
async function sendPRTrigger(
  id: string,
  usual: { path: string; method: 'POST' | 'PUT' },
  input: PRTriggerInput,
): Promise<PRTrigger> {
  const reviewed = input.reviewers.length > 0 && !!input.accounts
  try {
    const res = await templateRequest(
      reviewed ? `${prTriggerPath(id)}/reviewers` : usual.path,
      reviewed ? 'POST' : usual.method,
      input,
      PR_TRIGGER_SAVE_TIMEOUT_MS,
    )
    return readPRTrigger((await res.json()).trigger)
  } catch (err) {
    throw reviewed ? withoutReviewers(input, err) : err
  }
}

// Saves a new trigger, which approves it; id: as createSchedule's, and the
// proposal's own for one of an agent's (proposal). One held to the accounts
// shown goes to a path of its own, which an older Termote, that would not
// check them, refuses (405). Throws RequestError
// (run_user_only, pr_trigger_invalid, pr_author_unknown, pr_author_changed,
// proposal_gone, too_many_pr_triggers...).
export async function createPRTrigger(
  input: PRTriggerInput & { id: string; proposal?: string },
): Promise<PRTrigger> {
  const path =
    input.accounts || input.proposal
      ? prTriggerPath(input.id)
      : prTriggersPath()
  return sendPRTrigger(input.id, { path, method: 'POST' }, input)
}

// Changes trigger id as read at updated, approving it again; held to the
// accounts shown, as a POST, which an older Termote refuses (405). Throws
// RequestError (pr_trigger_changed, pr_trigger_not_found...).
export async function updatePRTrigger(
  id: string,
  input: PRTriggerInput & { updated: string },
): Promise<PRTrigger> {
  const method = input.accounts ? 'POST' : 'PUT'
  return sendPRTrigger(id, { path: prTriggerPath(id), method }, input)
}

// Removes trigger id as read at updated; its jobs stay. Throws
// RequestError (pr_trigger_changed, pr_trigger_not_found).
export async function deletePRTrigger(
  id: string,
  updated: string,
): Promise<void> {
  const q = new URLSearchParams({ updated })
  await templateRequest(`${prTriggerPath(id)}?${q}`, 'DELETE')
}

// Drops the cleanup waiting for the user's yes. Throws RequestError
// (finish_env_pwa_only).
export async function dismissFinishEnv(id: string): Promise<Job> {
  return (
    await jobRequest(
      `${apiBase()}/jobs/${encodeURIComponent(id)}/finish/env`,
      'DELETE',
    )
  ).job
}

// Whether the orchestrator that asked still runs in its pane (open asks);
// unknown: it is in the backend Termote used before
export interface AskLive {
  status: 'running' | 'gone' | 'unknown'
  paneId?: string
  ref?: string
}

// A question an orchestrator agent asked the user (termote agents ask). A
// view-only client gets id, state, job and created only. updated is sent
// back as read with an answer or a dismissal. dismissed: the user chose in
// the PWA not to answer it.
export interface Ask {
  id: string
  state: 'open' | 'answered' | 'dismissed'
  created: string
  // The job it is about, by id, and that job's title
  job?: string
  jobTitle?: string
  // The machine that job is on, by id and label (termote agents ask add
  // --job <machine>::<id>); absent for a job of this server
  machine?: string
  machineLabel?: string
  text?: string
  choices?: string[]
  createdBy?: string
  agent?: JobAgent
  answer?: string
  // The choice answered, 1-based
  choice?: number
  answeredBy?: 'pwa' | 'agent' | 'server'
  // Where an answer or a dismissal from the server's routes came from
  answeredVia?: 'pwa' | 'cli'
  reported?: boolean
  updated?: string
  live?: AskLive
  // review: files of its job's worktree for the user to approve or send
  // back, answered with choice 1 (Approve) or 2 (Request changes) and a note
  kind?: 'review'
  files?: string[]
  note?: string
  // An answer or a dismissal on its way to the agent that asked: pending
  // until it is typed into its box, undeliverable once the server gave up
  // (deliveryError: the last failure's code)
  delivery?: 'pending' | 'delivered' | 'undeliverable'
  deliveryError?: string
}

export interface AskList {
  asks: Ask[]
  // View-only: the open asks' ids, no content, no answer
  readOnly: boolean
  // This client may answer a review (a browser signed in): the server
  // refuses one from a server without sign-in, Basic auth or a command
  canReview: boolean
}

// Every ask the server keeps, answered ones too. Throws RequestError
// (jobs_unavailable; 404 from a server without asks).
// Only the open asks: the PWA shows no other, and an older server that
// answers every ask has them filtered where they are shown
export async function fetchAsks(): Promise<AskList> {
  // delivery=1: the answered ones still on their way too (an older
  // server leaves the parameter out)
  const res = await fetch(`${apiBase()}/asks?state=open&delivery=1`, {
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  })
  if (!res.ok) throw await requestError(res, true)
  const body = await res.json()
  return {
    asks: Array.isArray(body.asks) ? body.asks : [],
    readOnly: body.readOnly === true,
    canReview: body.canReview === true,
  }
}

// Answers the ask as it was when updated was read, with a choice (1-based)
// or with text; a review with its choice and, as text, an optional note.
// The server records it, then types it into the asker's input box:
// delivered when it went now (queued: the agent was working), otherwise the
// server keeps trying. Throws RequestError (ask_conflict, ask_closed,
// ask_busy, review_ask_user_only...).
export async function answerAsk(
  id: string,
  answer: { updated: string } & (
    | { choice: number; text?: string }
    | { text: string; choice?: never }
  ),
): Promise<{
  ask: Ask
  queued: boolean
  recorded: boolean
  delivered: boolean
}> {
  const res = await fetch(
    `${apiBase()}/asks/${encodeURIComponent(id)}/answer`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(answer),
      // It waits for the pane and pastes, as a message does: the server's
      // own budget bounds it
    },
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return {
    ask: body.ask,
    queued: body.queued === true,
    recorded: body.recorded === true,
    // An older server answers only once it typed the answer
    delivered: body.delivered !== false,
  }
}

// Dismisses the ask as it was when updated was read: recorded, then the
// asker is told as for an answer (an older server tells it nothing; wait
// --mine does). Throws RequestError (ask_conflict, ask_closed, ask_busy,
// review_ask_user_only...).
export async function dismissAsk(
  id: string,
  updated: string,
): Promise<{ ask: Ask }> {
  const res = await fetch(
    `${apiBase()}/asks/${encodeURIComponent(id)}/dismiss`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ updated }),
      // It may wait for the pane and paste, as an answer does
    },
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  return { ask: body.ask }
}

// The text of one file of a review ask, read only, as files/content answers
// it. Throws RequestError (review_file_invalid, review_no_worktree,
// ask_not_found; 404 from an older server).
export async function fetchAskFile(
  id: string,
  path: string,
): Promise<
  | { kind: 'text'; text: string; size: number }
  | { kind: 'unpreviewable'; reason: string; size: number }
> {
  const res = await fetch(
    `${apiBase()}/asks/${encodeURIComponent(id)}/files/content?path=${encodeURIComponent(path)}`,
    { signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS) },
  )
  if (!res.ok) throw await requestError(res)
  const body = await res.json()
  if (typeof body.text === 'string')
    return { kind: 'text', text: body.text, size: body.size ?? 0 }
  return {
    kind: 'unpreviewable',
    reason: String(body.reason ?? 'binary'),
    size: body.size ?? 0,
  }
}

// Where an image of a review ask is served from
export function askFileRawUrl(id: string, path: string): string {
  return `${apiBase()}/asks/${encodeURIComponent(id)}/files/raw?path=${encodeURIComponent(path)}`
}
