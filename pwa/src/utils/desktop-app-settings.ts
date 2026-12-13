import { isDesktop } from './desktop'

// The desktop app's own settings (desktop/internal/core/app_settings.go),
// kept by its Go side rather than the page: GET reads them, POST changes the
// ones given. desktop-net.ts adds the app's token to both.
export const APP_SETTINGS_PATH = '/desktop/app-settings'

// The settings in effect. closeAvailable, platform and awakeState are the
// app's to decide: closeAvailable is false on Linux without a tray icon,
// where closing the window quits whatever the setting says
export interface DesktopAppSettings {
  closeToBackground: boolean
  closeAvailable: boolean
  platform: string
  awake: DesktopAwakeChoices
  awakeState: DesktopAwakeState
}

// Keeping the computer awake while agents work (awake.go): the two choices
export interface DesktopAwakeChoices {
  whileWorking: boolean
  onBattery: boolean
}

// Why the app holds the computer awake or not
export type DesktopAwakeReason =
  | 'holding'
  | 'off'
  | 'battery'
  | 'noAgents'
  | 'unreachable'
  | 'unsupported'
  | 'failed'

const AWAKE_REASONS: readonly DesktopAwakeReason[] = [
  'holding',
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

// Changes the settings given; the settings in effect after, or null when the
// app refused or could not keep them
export async function changeDesktopAppSettings(
  change: DesktopAppSettingsChange,
): Promise<DesktopAppSettings | null> {
  if (!isDesktop()) return null
  try {
    const res = await fetch(APP_SETTINGS_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(change),
    })
    if (!res.ok) return null
    return read((await res.json()) as Record<string, unknown>)
  } catch {
    return null
  }
}
