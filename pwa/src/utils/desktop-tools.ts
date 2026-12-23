import { desktopRequest, type PhoneError } from './desktop-phone'

// Settings > Machines, Skills and the logs of Termote on this computer (desktop/internal/core/tools_page.go):
// each change runs the CLI of the Termote the app reaches, after the app's
// own native dialog for anything that connects, installs or removes. The
// page sends an alias, a label, a machine id or an agent; never a command, a
// flag or a host key: the app keeps the host key the user accepted itself.
export const MACHINES_PATH = '/desktop/machines'
export const MACHINES_SCAN_PATH = '/desktop/machines/scan'
export const MACHINES_CHECK_PATH = '/desktop/machines/check'
export const MACHINES_ADD_PATH = '/desktop/machines/add'
export const MACHINES_REMOVE_PATH = '/desktop/machines/remove'
export const MACHINES_ENABLED_PATH = '/desktop/machines/enabled'
export const USER_KEY_PATH = '/desktop/machines/user-key'
export const MACHINE_HOSTS_PATH = '/desktop/machines/hosts'
export const LOGS_PATH = '/desktop/logs'
export const LOGS_CLEAN_PATH = '/desktop/logs/clean'
export const SKILLS_PATH = '/desktop/skills'

// The CLI's rule for an alias (server/machine_store.go); the app checks it too
export const MACHINE_ALIAS_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/
export const MACHINE_LABEL_MAX = 64

// Lines of logs the app reads: from 50 to 2000
export const LOG_LINES = [200, 500, 2000] as const
export type LogLines = (typeof LOG_LINES)[number]
export type LogWhich = 'server' | 'all'

export type SkillAgentName = 'claude' | 'codex'
export const SKILL_AGENTS: readonly SkillAgentName[] = ['claude', 'codex']

export interface MachineEntry {
  id: string
  label: string
  // online, offline, connecting, incompatible, unauthorized, hostkey
  status: string
}

export interface MachineListing {
  machines: MachineEntry[]
  // The alias being added, '' when none
  adding: string
}

export interface MachineQuestion {
  flag: string
  value: string
  text: string
}

export interface MachineCheck {
  alias: string
  // The user's ssh logs in without a password
  login: boolean
  // The Termote found there, '' when none
  version: string
  // What the add asks, each in its own native dialog
  questions: MachineQuestion[]
  message: string
}

export interface UserKey {
  found: boolean
  created: boolean
  path: string
  key: string
  type: string
  fingerprint: string
}

export interface LogsText {
  text: string
  // Longer than the app keeps: its end is shown
  cut: boolean
}

export interface SkillAgent {
  agent: SkillAgentName
  // The agent is set up there
  configured: boolean
  installed: boolean
  // A directory of the skill's name Termote did not write
  foreign: boolean
  version: string
  // The installed skill is this Termote's
  current: boolean
  // The Termote plugin, which carries the same skill, is installed too
  plugin: boolean
  path: string
}

export interface SkillsState {
  version: string
  agents: SkillAgent[]
}

export type ToolError = PhoneError
export type Read<T> = { kind: 'ok'; value: T } | ToolError
// cancelled: the user said no in the app's dialog
export type Change<T> =
  | { kind: 'cancelled' }
  | { kind: 'ok'; value: T }
  | ToolError

function obj(v: unknown): Record<string, unknown> {
  return v && typeof v === 'object' ? (v as Record<string, unknown>) : {}
}

function str(v: unknown): string {
  return typeof v === 'string' ? v : ''
}

function list(v: unknown): unknown[] {
  return Array.isArray(v) ? v : []
}

export function readMachineListing(v: unknown): MachineListing {
  const d = obj(v)
  return {
    machines: list(d.machines).map((m) => {
      const e = obj(m)
      return { id: str(e.id), label: str(e.label), status: str(e.status) }
    }),
    adding: str(d.adding),
  }
}

export function readMachineCheck(v: unknown): MachineCheck {
  const d = obj(v)
  return {
    alias: str(d.alias),
    login: d.login === true,
    version: str(d.version),
    questions: list(d.questions).map((q) => {
      const e = obj(q)
      return { flag: str(e.flag), value: str(e.value), text: str(e.text) }
    }),
    message: str(d.message),
  }
}

export function readUserKey(v: unknown): UserKey {
  const d = obj(v)
  return {
    found: d.found === true,
    created: d.created === true,
    path: str(d.path),
    key: str(d.key),
    type: str(d.type),
    fingerprint: str(d.fingerprint),
  }
}

export function readSkills(v: unknown): SkillsState {
  const d = obj(v)
  const agents: SkillAgent[] = []
  for (const a of list(d.agents)) {
    const e = obj(a)
    const agent = str(e.agent)
    if (agent !== 'claude' && agent !== 'codex') continue
    agents.push({
      agent,
      configured: e.configured === true,
      installed: e.installed === true,
      foreign: e.foreign === true,
      version: str(e.version),
      current: e.current === true,
      plugin: e.plugin === true,
      path: str(e.path),
    })
  }
  return { version: str(d.version), agents }
}

// The machines this Termote reaches, with their status
export async function fetchMachineListing(): Promise<Read<MachineListing>> {
  const r = await desktopRequest(MACHINES_PATH)
  if (!r.ok) return r.e
  return { kind: 'ok', value: readMachineListing(r.d) }
}

// Connects to alias after the app asked, shows its host key in a dialog,
// then checks the machine: cancelled after a no in either dialog
export async function scanMachine(
  alias: string,
): Promise<Change<MachineCheck>> {
  const r = await desktopRequest(MACHINES_SCAN_PATH, { alias })
  if (!r.ok) return r.e
  if (r.d.asked !== true) return { kind: 'cancelled' }
  return { kind: 'ok', value: readMachineCheck(r.d) }
}

// Checks the machine being added again (after the user put their key on
// it); cancel forgets it, which answers cancelled
export async function checkMachine(
  cancel = false,
): Promise<Change<MachineCheck>> {
  const r = await desktopRequest(MACHINES_CHECK_PATH, cancel ? { cancel } : {})
  if (!r.ok) return r.e
  if (cancel || r.d.asked !== true) return { kind: 'cancelled' }
  return { kind: 'ok', value: readMachineCheck(r.d) }
}

// Adds the machine being added, each of its questions asked by the app
export async function addMachine(label: string): Promise<Change<string>> {
  const r = await desktopRequest(MACHINES_ADD_PATH, { label })
  if (!r.ok) return r.e
  if (r.d.added !== true) return { kind: 'cancelled' }
  return { kind: 'ok', value: str(r.d.label) }
}

// Removes machine id after the app asked whether its key leaves the machine
// too; the value is whether the key stays there
export async function removeMachine(id: string): Promise<Change<boolean>> {
  const r = await desktopRequest(MACHINES_REMOVE_PATH, { id })
  if (!r.ok) return r.e
  if (r.d.removed !== true) return { kind: 'cancelled' }
  return { kind: 'ok', value: r.d.keyKept === true }
}

// Disables machine id (Termote stops connecting to it, and keeps it in the
// list), or enables it again; the value is whether it is enabled
export async function setMachineEnabled(
  id: string,
  enabled: boolean,
): Promise<Change<boolean>> {
  const r = await desktopRequest(MACHINES_ENABLED_PATH, { id, enabled })
  if (!r.ok) return r.e
  return { kind: 'ok', value: r.d.enabled === true }
}

// The user's own public SSH key there; create makes one after the app asked
// when there is none
export async function fetchUserKey(create = false): Promise<Change<UserKey>> {
  const r = await desktopRequest(USER_KEY_PATH, create ? {} : undefined)
  if (!r.ok) return r.e
  if (r.d.asked !== true) return { kind: 'cancelled' }
  return { kind: 'ok', value: readUserKey(r.d) }
}

// The Host names of ~/.ssh/config there not added yet, to offer as an
// alias: names only, each one the alias rule takes
export async function fetchMachineHosts(): Promise<Read<string[]>> {
  const r = await desktopRequest(MACHINE_HOSTS_PATH)
  if (!r.ok) return r.e
  const hosts = list(r.d.hosts).filter(
    (h): h is string => typeof h === 'string' && MACHINE_ALIAS_RE.test(h),
  )
  return { kind: 'ok', value: hosts }
}

// The end of the logs
export async function fetchLogs(
  which: LogWhich,
  lines: LogLines,
): Promise<Read<LogsText>> {
  const q = new URLSearchParams({ which, lines: String(lines) })
  const r = await desktopRequest(`${LOGS_PATH}?${q}`)
  if (!r.ok) return r.e
  return { kind: 'ok', value: { text: str(r.d.text), cut: r.d.cut === true } }
}

// Empties the logs after the app asked; the value is the bytes they held
export async function cleanLogs(): Promise<Change<number>> {
  const r = await desktopRequest(LOGS_CLEAN_PATH, {})
  if (!r.ok) return r.e
  if (r.d.cleaned !== true) return { kind: 'cancelled' }
  const bytes = r.d.bytes
  return {
    kind: 'ok',
    value: typeof bytes === 'number' && Number.isFinite(bytes) ? bytes : 0,
  }
}

export async function fetchSkills(): Promise<Read<SkillsState>> {
  const r = await desktopRequest(SKILLS_PATH)
  if (!r.ok) return r.e
  return { kind: 'ok', value: readSkills(r.d) }
}

// Installs or removes the skill of one agent, then reads the state again
export async function changeSkill(
  agent: SkillAgentName,
  action: 'install' | 'uninstall',
): Promise<Read<SkillsState>> {
  const r = await desktopRequest(SKILLS_PATH, { agent, action })
  if (!r.ok) return r.e
  return { kind: 'ok', value: readSkills(r.d) }
}

// Sent when this page added, disabled, enabled or removed a machine: the sidebar's list
// (use-machines.ts) reads it again at once
export const MACHINES_CHANGED = 'termote:machines-changed'

export function machinesChanged(): void {
  window.dispatchEvent(new Event(MACHINES_CHANGED))
}
