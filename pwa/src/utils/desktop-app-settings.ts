import { isDesktop } from './desktop'

// The desktop app's own settings (desktop/internal/core/app_settings.go),
// kept by its Go side rather than the page: GET reads them, POST changes the
// ones given. desktop-net.ts adds the app's token to both.
export const APP_SETTINGS_PATH = '/desktop/app-settings'

// The settings in effect. closeAvailable and platform are the app's to
// decide: false on Linux without a tray icon, where closing the window
// quits whatever the setting says
export interface DesktopAppSettings {
  closeToBackground: boolean
  closeAvailable: boolean
  platform: string
}

// What the page may change
export interface DesktopAppSettingsChange {
  closeToBackground?: boolean
}

function read(d: Record<string, unknown>): DesktopAppSettings {
  return {
    closeToBackground: d.closeToBackground !== false,
    closeAvailable: d.closeAvailable === true,
    platform: typeof d.platform === 'string' ? d.platform : '',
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
