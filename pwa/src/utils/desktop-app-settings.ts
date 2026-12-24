import { isDesktop } from './desktop'

// The desktop app's own settings (desktop/internal/core/app_settings.go),
// kept by its Go side rather than the page: GET reads them, POST changes the
// ones given. desktop-net.ts adds the app's token to both.
export const APP_SETTINGS_PATH = '/desktop/app-settings'

// The settings in effect. closeAvailable, platform, awakeState,
// shortcutState and shortcutMode are the app's to decide: closeAvailable is
// false on Linux without a tray icon, where closing the window quits
// whatever the setting says
export interface DesktopAppSettings {
  closeToBackground: boolean
  closeAvailable: boolean
  platform: string
  awake: DesktopAwakeChoices
  awakeState: DesktopAwakeState
  shortcuts: DesktopShortcuts
  shortcutState: Record<DesktopShortcutAction, DesktopShortcutStatus>
  shortcutMode: DesktopShortcutMode
  // The interface size of every window, one of DESKTOP_ZOOM_STEPS
  zoom: number
  // Opening the app at login: the switch, what the OS does (read from it
  // each time), why this copy cannot when unavailable, and whether the app
  // can open the OS's list of startup apps
  launchAtLogin: boolean
  launchAtLoginState: DesktopLaunchState
  launchAtLoginReason: DesktopLaunchReason | ''
  startupSettings: boolean
  // Who opens termote:// links (link_handler.go)
  linkHandler: DesktopLinkHandler
  // A newer release of the app is downloaded on its own and waits for the
  // user's Restart (on by default)
  autoDownloadUpdates: boolean
  // Debug mode as set here (off by default); the app turns it off by itself
  // after 24 hours
  debug: boolean
  // How this run turned debug mode on by itself, which the switch does not
  // turn off: the variable, the argument, or neither
  debugRun: 'env' | 'flag' | ''
}

// Who opens termote:// links now: this copy (registered from here),
// another copy or app, none, this copy's installer (nothing to change),
// or none this copy can register (a build from source, an extracted
// AppImage, a temporary folder)
export type DesktopLinkHandler =
  | 'this'
  | 'other'
  | 'none'
  | 'installed'
  | 'unavailable'

const LINK_HANDLERS: readonly DesktopLinkHandler[] = [
  'this',
  'other',
  'none',
  'installed',
  'unavailable',
]

// What opening at login does now (desktop/internal/core/autostart.go)
export type DesktopLaunchState =
  | 'on'
  | 'off'
  | 'disabledBySystem'
  | 'unverified'
  | 'unavailable'
  | 'managedByPolicy'

const LAUNCH_STATES: readonly DesktopLaunchState[] = [
  'on',
  'off',
  'disabledBySystem',
  'unverified',
  'unavailable',
  'managedByPolicy',
]

// Why this copy cannot open at login
export type DesktopLaunchReason =
  | 'dev'
  | 'dmg'
  | 'translocated'
  | 'extracted'
  | 'temp'
  | 'store'

const LAUNCH_REASONS: readonly DesktopLaunchReason[] = [
  'dev',
  'dmg',
  'translocated',
  'extracted',
  'temp',
  'store',
]

// The interface sizes the app offers (desktop/internal/core/zoom.go), the
// smallest first; it refuses any other
export const DESKTOP_ZOOM_STEPS: readonly number[] = [
  0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2,
]

// The size one step from zoom: up when dir > 0, down when dir < 0; the
// same at an end
export function nextDesktopZoom(zoom: number, dir: number): number {
  const i = DESKTOP_ZOOM_STEPS.indexOf(zoom)
  const j = Math.min(
    DESKTOP_ZOOM_STEPS.length - 1,
    Math.max(0, i + Math.sign(dir)),
  )
  return DESKTOP_ZOOM_STEPS[j] as number
}

// The global shortcuts (global_shortcuts.go): a chord per action as
// utils/shortcuts.ts writes it, '' for none
export type DesktopShortcutAction = 'toggle' | 'nextWaiting'

export const DESKTOP_SHORTCUT_ACTIONS: readonly DesktopShortcutAction[] = [
  'toggle',
  'nextWaiting',
]

export type DesktopShortcuts = Record<DesktopShortcutAction, string>

// What a shortcut does now
export type DesktopShortcutStatus =
  | 'none'
  | 'active'
  | 'taken'
  | 'requested'
  | 'refused'
  | 'unsupported'

const SHORTCUT_STATUSES: readonly DesktopShortcutStatus[] = [
  'none',
  'active',
  'taken',
  'requested',
  'refused',
  'unsupported',
]

// How the desktop gives the app global shortcuts: at once (Windows, macOS,
// X11), through the desktop portal that decides the key (Wayland), or not
export type DesktopShortcutMode = 'direct' | 'portal' | 'unsupported'

const SHORTCUT_MODES: readonly DesktopShortcutMode[] = [
  'direct',
  'portal',
  'unsupported',
]

// Keeping the computer awake while agents work (awake.go): the two choices
export interface DesktopAwakeChoices {
  whileWorking: boolean
  onBattery: boolean
}

// Why the app holds the computer awake or not
export type DesktopAwakeReason =
  | 'holding'
  | 'holdingPending'
  | 'off'
  | 'battery'
  | 'noAgents'
  | 'unreachable'
  | 'unsupported'
  | 'failed'

const AWAKE_REASONS: readonly DesktopAwakeReason[] = [
  'holding',
  'holdingPending',
  'off',
  'battery',
  'noAgents',
  'unreachable',
  'unsupported',
  'failed',
]

// What the app does now, read only
export interface DesktopAwakeState {
  supported: boolean
  holding: boolean
  working: number
  onBattery: boolean
  reason: DesktopAwakeReason
}

// What the page may change
export interface DesktopAppSettingsChange {
  closeToBackground?: boolean
  awake?: Partial<DesktopAwakeChoices>
  shortcuts?: Partial<DesktopShortcuts>
  zoom?: number
  launchAtLogin?: boolean
  autoDownloadUpdates?: boolean
  // Has the app open the OS's list of startup apps (Windows)
  openStartupSettings?: true
  // Registers this copy to open termote:// links, or removes that
  linkHandler?: boolean
  debug?: boolean
}

function obj(v: unknown): Record<string, unknown> {
  return typeof v === 'object' && v !== null
    ? (v as Record<string, unknown>)
    : {}
}

function readAwakeState(v: unknown): DesktopAwakeState {
  const d = obj(v)
  const reason = AWAKE_REASONS.find((r) => r === d.reason) ?? 'unsupported'
  const working = typeof d.working === 'number' && d.working > 0 ? d.working : 0
  return {
    supported: d.supported === true,
    holding: d.holding === true,
    working: Math.floor(working),
    onBattery: d.onBattery === true,
    reason,
  }
}

function readShortcuts(v: unknown): DesktopShortcuts {
  const d = obj(v)
  return {
    toggle: typeof d.toggle === 'string' ? d.toggle : '',
    nextWaiting: typeof d.nextWaiting === 'string' ? d.nextWaiting : '',
  }
}

function readShortcutState(
  v: unknown,
): Record<DesktopShortcutAction, DesktopShortcutStatus> {
  const d = obj(v)
  const of = (a: DesktopShortcutAction) =>
    SHORTCUT_STATUSES.find((s) => s === d[a]) ?? 'unsupported'
  return { toggle: of('toggle'), nextWaiting: of('nextWaiting') }
}

function read(d: Record<string, unknown>): DesktopAppSettings {
  const awake = obj(d.awake)
  return {
    closeToBackground: d.closeToBackground !== false,
    closeAvailable: d.closeAvailable === true,
    platform: typeof d.platform === 'string' ? d.platform : '',
    awake: {
      whileWorking: awake.whileWorking !== false,
      onBattery: awake.onBattery === true,
    },
    awakeState: readAwakeState(d.awakeState),
    shortcuts: readShortcuts(d.shortcuts),
    shortcutState: readShortcutState(d.shortcutState),
    shortcutMode:
      SHORTCUT_MODES.find((m) => m === d.shortcutMode) ?? 'unsupported',
    zoom: DESKTOP_ZOOM_STEPS.find((z) => z === d.zoom) ?? 1,
    launchAtLogin: d.launchAtLogin === true,
    launchAtLoginState:
      LAUNCH_STATES.find((st) => st === d.launchAtLoginState) ?? 'unavailable',
    launchAtLoginReason:
      LAUNCH_REASONS.find((r) => r === d.launchAtLoginReason) ?? '',
    startupSettings: d.startupSettings === true,
    linkHandler:
      LINK_HANDLERS.find((h) => h === d.linkHandler) ?? 'unavailable',
    autoDownloadUpdates: d.autoDownloadUpdates !== false,
    debug: d.debug === true,
    debugRun: d.debugRun === 'env' || d.debugRun === 'flag' ? d.debugRun : '',
  }
}

// Reads the settings; null outside the desktop app or when the app does not
// answer them
export async function fetchDesktopAppSettings(): Promise<DesktopAppSettings | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(APP_SETTINGS_PATH)
    if (!res.ok) return null
    return read((await res.json()) as Record<string, unknown>)
  } catch {
    return null
  }
}

// Why the app did not keep a change: taken (another app holds the key, the
// old one stays), bad (not a key the app takes), or anything else
export type DesktopAppSettingsError = 'taken' | 'bad' | 'failed'

async function post(
  change: DesktopAppSettingsChange,
): Promise<DesktopAppSettings | DesktopAppSettingsError> {
  if (!isDesktop()) return 'failed'
  try {
    const res = await fetch(APP_SETTINGS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(change),
    })
    if (!res.ok) {
      const code = obj(await res.json().catch(() => null)).code
      return code === 'shortcut_taken'
        ? 'taken'
        : code === 'bad_shortcut'
          ? 'bad'
          : 'failed'
    }
    return read((await res.json()) as Record<string, unknown>)
  } catch {
    return 'failed'
  }
}

// Changes the settings given; the settings in effect after, or null when the
// app refused or could not keep them
export async function changeDesktopAppSettings(
  change: DesktopAppSettingsChange,
): Promise<DesktopAppSettings | null> {
  const r = await post(change)
  return typeof r === 'string' ? null : r
}

// Gives a global shortcut its chord ('' removes its key): the settings in
// effect after, or why the app did not keep it
export function setDesktopShortcut(
  action: DesktopShortcutAction,
  chord: string,
): Promise<DesktopAppSettings | DesktopAppSettingsError> {
  return post({ shortcuts: { [action]: chord } })
}
