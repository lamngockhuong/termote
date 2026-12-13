import { useEffect, useId, useRef, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import {
  changeDesktopAppSettings,
  type DesktopAppSettings,
  fetchDesktopAppSettings,
} from '../utils/desktop-app-settings'
import { Switch } from './ui/switch'

// Settings > Desktop app (the desktop app only): what the app itself does,
// kept by its Go side. Closing the window keeps the app running in the
// background where something shows it again (a tray icon, the Dock); on
// Linux without a tray icon the switch is locked, closing quits there.
export function DesktopAppSection() {
  const { t } = useT()
  const titleId = useId()
  const [state, setState] = useState<DesktopAppSettings | null>(null)
  const [error, setError] = useState(false)
  const [busy, setBusy] = useState(false)
  // A reply after the section closed shows nothing
  const closed = useRef(false)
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
  }, [])

  const change = async (on: boolean) => {
    setBusy(true)
    setError(false)
    const s = await changeDesktopAppSettings({ closeToBackground: on })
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

  return (
    <div className="flex flex-col gap-2 px-4 py-2.5 ui-native:bg-surface-raised">
      <div className="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1 basis-40">
          <p
            id={titleId}
            className="m-0 block text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]"
          >
            {t('settings.desktopApp.closeToBackground')}
          </p>
          {desc && <p className="m-0 text-[12px] text-fg-muted">{desc}</p>}
        </div>
        <Switch
          labelledBy={titleId}
          checked={available && state.closeToBackground}
          disabled={!available || busy}
          onChange={(v) => void change(v)}
        />
      </div>
      {error && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t('settings.desktopApp.error')}
        </p>
      )}
    </div>
  )
}
