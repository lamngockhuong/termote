import { useEffect, useId, useRef, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import {
  changeDesktopAppSettings,
  type DesktopAppSettings,
  type DesktopAppSettingsChange,
  type DesktopAwakeState,
  fetchDesktopAppSettings,
} from '../utils/desktop-app-settings'
import { Switch } from './ui/switch'

// How often the section reads again while open, so the line about keeping
// the computer awake follows the agents (and the menu's changes)
export const DESKTOP_APP_POLL_MS = 5000

// The line under the awake switches for each reason the app gives; none
// while the setting is off
const AWAKE_STATUS: Partial<Record<DesktopAwakeState['reason'], MessageKey>> = {
  battery: 'settings.desktopApp.awake.status.battery',
  noAgents: 'settings.desktopApp.awake.status.noAgents',
  unreachable: 'settings.desktopApp.awake.status.unreachable',
  unsupported: 'settings.desktopApp.awake.status.unsupported',
  failed: 'settings.desktopApp.awake.status.failed',
}

function awakeStatus(
  t: ReturnType<typeof useT>['t'],
  s: DesktopAwakeState,
): string {
  if (s.reason === 'holding') {
    return t('settings.desktopApp.awake.status.holding', { count: s.working })
  }
  const key = AWAKE_STATUS[s.reason]
  return key ? t(key) : ''
}

// One setting: its title, what it does, its switch
function Row({
  title,
  desc,
  checked,
  disabled,
  onChange,
}: {
  title: string
  desc?: string
  checked: boolean
  disabled: boolean
  onChange: (on: boolean) => void
}) {
  const titleId = useId()
  return (
    <div className="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-2">
      <div className="min-w-0 flex-1 basis-40">
        <p
          id={titleId}
          className="m-0 block text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]"
        >
          {title}
        </p>
        {desc && <p className="m-0 text-[12px] text-fg-muted">{desc}</p>}
      </div>
      <Switch
        labelledBy={titleId}
        checked={checked}
        disabled={disabled}
        onChange={onChange}
      />
    </div>
  )
}

// Settings > Desktop app (the desktop app only): what the app itself does,
// kept by its Go side. Closing the window keeps the app running in the
// background where something shows it again (a tray icon, the Dock); on
// Linux without a tray icon the switch is locked, closing quits there.
// Keeping the computer awake while the agents of this Termote work, on
// battery too when chosen, with what the app does now under the switches.
export function DesktopAppSection() {
  const { t } = useT()
  const awakeId = useId()
  const [state, setState] = useState<DesktopAppSettings | null>(null)
  const [error, setError] = useState(false)
  const [busy, setBusy] = useState(false)
  // A reply after the section closed shows nothing; a read again while a
  // change is on its way is dropped (the change's reply is newer)
  const closed = useRef(false)
  const changing = useRef(false)
  useEffect(
    () => () => {
      closed.current = true
    },
    [],
  )

  useEffect(() => {
    void fetchDesktopAppSettings().then((s) => {
      if (closed.current) return
      setState(s)
      setError(s === null)
    })
    const id = window.setInterval(() => {
      void fetchDesktopAppSettings().then((s) => {
        if (closed.current || changing.current || !s) return
        setState(s)
      })
    }, DESKTOP_APP_POLL_MS)
    return () => window.clearInterval(id)
  }, [])

  const change = async (c: DesktopAppSettingsChange) => {
    setBusy(true)
    setError(false)
    changing.current = true
    const s = await changeDesktopAppSettings(c)
    changing.current = false
    if (closed.current) return
    setBusy(false)
    if (s) setState(s)
    else setError(true)
  }

  const available = state?.closeAvailable === true
  const desc = !state
    ? ''
    : !available
      ? t('settings.desktopApp.noTray')
      : state.platform === 'darwin'
        ? t('settings.desktopApp.closeToBackgroundDesc.dock')
        : t('settings.desktopApp.closeToBackgroundDesc.tray')
  const awake = state?.awake
  const status = state ? awakeStatus(t, state.awakeState) : ''

  return (
    <div className="flex flex-col gap-2 px-4 py-2.5 ui-native:bg-surface-raised">
      <Row
        title={t('settings.desktopApp.closeToBackground')}
        desc={desc}
        checked={available && state.closeToBackground}
        disabled={!available || busy}
        onChange={(v) => void change({ closeToBackground: v })}
      />
      <section aria-labelledby={awakeId} className="flex flex-col">
        <h3
          id={awakeId}
          className="m-0 pt-2 text-[12px] font-semibold uppercase tracking-wide text-fg-muted"
        >
          {t('settings.desktopApp.awake.title')}
        </h3>
        <Row
          title={t('settings.desktopApp.awake.whileWorking')}
          desc={t('settings.desktopApp.awake.desc')}
          checked={awake?.whileWorking === true}
          disabled={!state || busy}
          onChange={(v) => void change({ awake: { whileWorking: v } })}
        />
        <Row
          title={t('settings.desktopApp.awake.onBattery')}
          checked={awake?.onBattery === true}
          disabled={!awake?.whileWorking || busy}
          onChange={(v) => void change({ awake: { onBattery: v } })}
        />
        {status && (
          <p role="status" className="m-0 text-[12px] text-fg-muted">
            {status}
          </p>
        )}
      </section>
      {error && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t('settings.desktopApp.error')}
        </p>
      )}
    </div>
  )
}
