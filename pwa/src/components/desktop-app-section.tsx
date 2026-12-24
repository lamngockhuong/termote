import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { useUpdateCheck } from '../hooks/use-update-check'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import {
  changeDesktopAppSettings,
  DESKTOP_SHORTCUT_ACTIONS,
  DESKTOP_ZOOM_STEPS,
  type DesktopAppSettings,
  type DesktopAppSettingsChange,
  type DesktopAppSettingsError,
  type DesktopAwakeState,
  type DesktopLaunchReason,
  type DesktopShortcutAction,
  type DesktopShortcutStatus,
  fetchDesktopAppSettings,
  nextDesktopZoom,
  setDesktopShortcut,
} from '../utils/desktop-app-settings'
import { chordFromEvent, formatChord, MODIFIER_CODE } from '../utils/shortcuts'
import { DesktopAppLog } from './desktop-app-log'
import { HintRow } from './row-hint'
import { Button } from './ui/button'
import { Switch } from './ui/switch'

// How often the section reads again while open, so the line about keeping
// the computer awake follows the agents (and the menu's changes)
export const DESKTOP_APP_POLL_MS = 5000

// The line under the awake switches for each reason the app gives; none
// while the setting is off
const AWAKE_STATUS: Partial<Record<DesktopAwakeState['reason'], MessageKey>> = {
  holdingPending: 'settings.desktopApp.awake.status.holdingPending',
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

const SHORTCUT_TITLES: Record<DesktopShortcutAction, MessageKey> = {
  toggle: 'settings.desktopApp.shortcuts.toggle',
  nextWaiting: 'settings.desktopApp.shortcuts.nextWaiting',
}

// The line under a shortcut for what the app says of it
const SHORTCUT_STATUS: Partial<Record<DesktopShortcutStatus, MessageKey>> = {
  taken: 'settings.desktopApp.shortcuts.status.taken',
  refused: 'settings.desktopApp.shortcuts.status.refused',
}

// Why the app did not keep a key
const SHORTCUT_ERRORS: Record<DesktopAppSettingsError, MessageKey> = {
  taken: 'settings.desktopApp.shortcuts.error.taken',
  bad: 'settings.desktopApp.shortcuts.error.bad',
  failed: 'settings.desktopApp.error',
}

// A chord a global shortcut can take: a key with a modifier besides Shift
// (the app checks it again)
function globalChord(chord: string | undefined): chord is string {
  return !!chord && chord.includes('+') && !/^Shift\+[^+]+$/.test(chord)
}

// The two global shortcuts: each one's key, recorded from the next key
// pressed (Escape gives up), removed with its button; what the app says of
// it under it. Wayland's portal decides the final key; a desktop without
// a way to has nothing to change.
function GlobalShortcuts({
  state,
  busy,
  onSet,
}: {
  state: DesktopAppSettings
  busy: boolean
  onSet: (
    action: DesktopShortcutAction,
    chord: string,
  ) => Promise<DesktopAppSettingsError | undefined>
}) {
  const { t } = useT()
  const titleId = useId()
  const apple = state.platform === 'darwin'
  const unsupported = state.shortcutMode === 'unsupported'
  const [recording, setRecording] = useState<DesktopShortcutAction | null>(null)
  const [problem, setProblem] = useState<{
    action: DesktopShortcutAction
    text: string
  }>()

  useEffect(() => {
    if (!recording) return
    const onKey = (e: KeyboardEvent) => {
      e.preventDefault()
      e.stopPropagation()
      if (MODIFIER_CODE.test(e.code)) return
      const plain = !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey
      if (e.key === 'Escape' && plain) {
        setProblem(undefined)
        setRecording(null)
        return
      }
      const chord = chordFromEvent(e, apple)
      if (!globalChord(chord)) {
        setProblem({
          action: recording,
          text: t('settings.desktopApp.shortcuts.needsModifier', {
            mod: apple ? '⌘' : 'Ctrl',
            meta: apple ? '⌃' : 'Win',
          }),
        })
        return
      }
      const action = recording
      setRecording(null)
      setProblem(undefined)
      void onSet(action, chord).then((err) => {
        if (err) setProblem({ action, text: t(SHORTCUT_ERRORS[err]) })
      })
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [recording, apple, t, onSet])

  const note = unsupported
    ? t('settings.desktopApp.shortcuts.unsupported')
    : state.shortcutMode === 'portal'
      ? t('settings.desktopApp.shortcuts.portal')
      : ''

  return (
    <section aria-labelledby={titleId} className="flex flex-col">
      <h3
        id={titleId}
        className="m-0 pt-2 text-[12px] font-semibold uppercase tracking-wide text-fg-muted"
      >
        {t('settings.desktopApp.shortcuts.title')}
      </h3>
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.desktopApp.shortcuts.desc')}
      </p>
      {note && (
        <p role="note" className="m-0 text-[12px] text-fg-muted">
          {note}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {DESKTOP_SHORTCUT_ACTIONS.map((action) => {
          const title = t(SHORTCUT_TITLES[action])
          const chord = state.shortcuts[action]
          const status = SHORTCUT_STATUS[state.shortcutState[action]]
          const text =
            problem?.action === action ? problem.text : status && t(status)
          return (
            <li
              key={action}
              className="flex min-h-12 flex-wrap items-center gap-x-2 gap-y-1 border-b border-border py-1.5 last:border-0"
            >
              <span className="min-w-0 flex-1 basis-40 text-[15px] text-fg ui-terminal:text-[13px]">
                {title}
              </span>
              <kbd className="rounded-control border border-border px-1.5 font-ui text-[12px] text-fg-muted">
                {chord
                  ? formatChord(chord, apple)
                  : t('settings.desktopApp.shortcuts.notSet')}
              </kbd>
              <Button
                variant="secondary"
                size="sm"
                disabled={unsupported || busy}
                aria-label={t('settings.shortcuts.changeName', {
                  name: title,
                })}
                onClick={() => {
                  setProblem(undefined)
                  setRecording(recording === action ? null : action)
                }}
              >
                {recording === action
                  ? t('settings.shortcuts.pressKeys')
                  : t('settings.shortcuts.change')}
              </Button>
              {chord && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  aria-label={t('settings.shortcuts.removeName', {
                    name: title,
                  })}
                  onClick={() => {
                    setProblem(undefined)
                    setRecording(null)
                    void onSet(action, '')
                  }}
                >
                  {t('settings.shortcuts.remove')}
                </Button>
              )}
              {recording === action && (
                <span aria-live="polite" className="sr-only">
                  {t('settings.shortcuts.recording', { name: title })}
                </span>
              )}
              {text && (
                <span
                  className="basis-full text-[12px] text-warning"
                  role={problem?.action === action ? 'alert' : undefined}
                >
                  {text}
                </span>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}

// The interface size of every window: smaller, the size now, larger, and
// back to 100%; the keys that change it in any window under its title
function ZoomRow({
  zoom,
  apple,
  disabled,
  onChange,
}: {
  zoom: number
  apple: boolean
  disabled: boolean
  onChange: (zoom: number) => void
}) {
  const { t } = useT()
  const titleId = useId()
  const min = DESKTOP_ZOOM_STEPS[0]
  const max = DESKTOP_ZOOM_STEPS[DESKTOP_ZOOM_STEPS.length - 1]
  return (
    <section aria-labelledby={titleId}>
      <HintRow
        className="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-2"
        title={t('settings.desktopApp.zoom.title')}
        titleId={titleId}
        desc={t('settings.desktopApp.zoom.desc', {
          mod: apple ? 'Cmd' : 'Ctrl',
        })}
      >
        {(hintId) => (
          <div className="flex items-center gap-1">
            <Button
              variant="secondary"
              size="sm"
              disabled={disabled || zoom === min}
              aria-label={t('settings.desktopApp.zoom.smaller')}
              aria-describedby={hintId}
              onClick={() => onChange(nextDesktopZoom(zoom, -1))}
            >
              −
            </Button>
            <span
              aria-live="polite"
              className="min-w-12 text-center font-ui text-[13px] tabular-nums text-fg"
            >
              {Math.round(zoom * 100)}%
            </span>
            <Button
              variant="secondary"
              size="sm"
              disabled={disabled || zoom === max}
              aria-label={t('settings.desktopApp.zoom.larger')}
              aria-describedby={hintId}
              onClick={() => onChange(nextDesktopZoom(zoom, 1))}
            >
              +
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={disabled || zoom === 1}
              onClick={() => onChange(1)}
            >
              {t('settings.desktopApp.zoom.reset')}
            </Button>
          </div>
        )}
      </HintRow>
    </section>
  )
}

// Why this copy cannot open at login
const LAUNCH_REASONS: Record<DesktopLaunchReason, MessageKey> = {
  dev: 'settings.desktopApp.launchAtLogin.reason.dev',
  dmg: 'settings.desktopApp.launchAtLogin.reason.dmg',
  translocated: 'settings.desktopApp.launchAtLogin.reason.translocated',
  extracted: 'settings.desktopApp.launchAtLogin.reason.extracted',
  temp: 'settings.desktopApp.launchAtLogin.reason.temp',
  store: 'settings.desktopApp.launchAtLogin.reason.store',
}

// Opening the app at login: how it starts, and under it what the OS does
// when that is not plain on or off. Turned off in the OS's own settings,
// the switch is locked: it is turned on again there (Windows: a button
// opens them). Set by the organization's policy (the Microsoft Store
// copy's startup task), it is locked in that position
function LaunchAtLoginRow({
  state,
  busy,
  onChange,
}: {
  state: DesktopAppSettings
  busy: boolean
  onChange: (c: DesktopAppSettingsChange) => void
}) {
  const { t } = useT()
  const s = state.launchAtLoginState
  const desc = !state.closeAvailable
    ? t('settings.desktopApp.launchAtLoginDesc.minimised')
    : state.platform === 'darwin'
      ? t('settings.desktopApp.launchAtLoginDesc.dock')
      : t('settings.desktopApp.launchAtLoginDesc.tray')
  const note =
    s === 'unavailable'
      ? state.launchAtLoginReason &&
        t(LAUNCH_REASONS[state.launchAtLoginReason])
      : s === 'disabledBySystem'
        ? state.platform === 'windows'
          ? t('settings.desktopApp.launchAtLogin.disabled.windows')
          : t('settings.desktopApp.launchAtLogin.disabled.linux')
        : s === 'unverified'
          ? t('settings.desktopApp.launchAtLogin.unverified')
          : s === 'managedByPolicy'
            ? t('settings.desktopApp.launchAtLogin.managedByPolicy')
            : ''
  return (
    <div className="flex flex-col">
      <Row
        title={t('settings.desktopApp.launchAtLogin')}
        desc={desc}
        checked={state.launchAtLogin}
        disabled={
          s === 'unavailable' ||
          s === 'disabledBySystem' ||
          s === 'managedByPolicy' ||
          busy
        }
        onChange={(v) => onChange({ launchAtLogin: v })}
      />
      {note && (
        <p role="note" className="m-0 text-[12px] text-fg-muted">
          {note}
        </p>
      )}
      {s === 'disabledBySystem' && state.startupSettings && (
        <div className="pt-1">
          <Button
            variant="secondary"
            size="sm"
            disabled={busy}
            onClick={() => onChange({ openStartupSettings: true })}
          >
            {t('settings.desktopApp.launchAtLogin.openSettings')}
          </Button>
        </div>
      )}
    </div>
  )
}

// Who opens termote:// links: what the installer set up (nothing to change
// here), or for a zip or an AppImage a button that registers this copy, or
// removes that. None for a copy that cannot be registered
function LinkHandlerRow({
  state,
  busy,
  onChange,
}: {
  state: DesktopAppSettings
  busy: boolean
  onChange: (c: DesktopAppSettingsChange) => void
}) {
  const { t } = useT()
  const titleId = useId()
  const h = state.linkHandler
  if (h === 'unavailable') return null
  const status =
    h === 'installed'
      ? t('settings.desktopApp.linkHandlerInstalled')
      : h === 'this'
        ? t('settings.desktopApp.linkHandlerThis')
        : h === 'other'
          ? t('settings.desktopApp.linkHandlerOther')
          : ''
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-1">
      <h3
        id={titleId}
        className="m-0 pt-2 text-[12px] font-semibold uppercase tracking-wide text-fg-muted"
      >
        {t('settings.desktopApp.linkHandler')}
      </h3>
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.desktopApp.linkHandlerDesc')}
      </p>
      {status && <p className="m-0 text-[12px] text-fg-muted">{status}</p>}
      {h !== 'installed' && (
        <div>
          <Button
            variant="secondary"
            size="sm"
            disabled={busy}
            onClick={() => onChange({ linkHandler: h !== 'this' })}
          >
            {h === 'this'
              ? t('settings.desktopApp.linkHandlerRemove')
              : t('settings.desktopApp.linkHandlerUse')}
          </Button>
        </div>
      )}
    </section>
  )
}

// One setting: its title, what it does (out of sight, RowHint), why it is
// held (note, shown always), its switch
function Row({
  title,
  desc,
  note,
  checked,
  disabled,
  onChange,
}: {
  title: string
  desc?: string
  note?: string
  checked: boolean
  disabled: boolean
  onChange: (on: boolean) => void
}) {
  const titleId = useId()
  return (
    <HintRow
      className="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-2"
      title={title}
      titleId={titleId}
      desc={desc}
      note={note}
    >
      <Switch
        labelledBy={titleId}
        checked={checked}
        disabled={disabled}
        onChange={onChange}
      />
    </HintRow>
  )
}

// Settings > Desktop app (the desktop app only): what the app itself does,
// kept by its Go side. Closing the window keeps the app running in the
// background where something shows it again (a tray icon, the Dock); on
// Linux without a tray icon the switch is locked, closing quits there.
// Keeping the computer awake while the agents of this Termote work, on
// battery too when chosen, with what the app does now under the switches.
// The global shortcuts' keys, none until chosen. The interface size of
// every window. Opening the app at login, off until turned on. Who opens
// termote:// links. Downloading the app's new version on its own, only where
// the app updates itself (not a Store copy).
export function DesktopAppSection() {
  const { t } = useT()
  const { app } = useUpdateCheck()
  const selfUpdates = app?.canUpdate === true && app.store !== true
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

  // A global shortcut's key: why the app did not keep it, shown under it
  const setShortcut = useCallback(
    async (action: DesktopShortcutAction, chord: string) => {
      setBusy(true)
      setError(false)
      changing.current = true
      const r = await setDesktopShortcut(action, chord)
      changing.current = false
      if (closed.current) return undefined
      setBusy(false)
      if (typeof r === 'string') return r
      setState(r)
      return undefined
    },
    [],
  )

  const available = state?.closeAvailable === true
  const desc = !state
    ? undefined
    : state.platform === 'darwin'
      ? t('settings.desktopApp.closeToBackgroundDesc.dock')
      : t('settings.desktopApp.closeToBackgroundDesc.tray')
  // Why it is held: no tray icon to show the app again
  const held = state && !available ? t('settings.desktopApp.noTray') : undefined
  const awake = state?.awake
  const status = state ? awakeStatus(t, state.awakeState) : ''

  return (
    <div className="flex flex-col gap-2 px-4 py-2.5 ui-native:bg-surface-raised">
      {state && (
        <LaunchAtLoginRow
          state={state}
          busy={busy}
          onChange={(c) => void change(c)}
        />
      )}
      <Row
        title={t('settings.desktopApp.closeToBackground')}
        desc={held ? undefined : desc}
        note={held}
        checked={available && state.closeToBackground}
        disabled={!available || busy}
        onChange={(v) => void change({ closeToBackground: v })}
      />
      {state && (
        <ZoomRow
          zoom={state.zoom}
          apple={state.platform === 'darwin'}
          disabled={busy}
          onChange={(zoom) => void change({ zoom })}
        />
      )}
      {state && selfUpdates && (
        <Row
          title={t('settings.desktopApp.autoDownloadUpdates')}
          desc={t('settings.desktopApp.autoDownloadUpdatesDesc')}
          checked={state.autoDownloadUpdates}
          disabled={busy}
          onChange={(v) => void change({ autoDownloadUpdates: v })}
        />
      )}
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
      {state && (
        <GlobalShortcuts state={state} busy={busy} onSet={setShortcut} />
      )}
      {state && (
        <LinkHandlerRow
          state={state}
          busy={busy}
          onChange={(c) => void change(c)}
        />
      )}
      {state && (
        <Row
          title={t('settings.desktopApp.debug')}
          desc={t('settings.desktopApp.debugDesc')}
          note={
            state.debugRun === 'env'
              ? t('settings.desktopApp.debugRunEnv')
              : state.debugRun === 'flag'
                ? t('settings.desktopApp.debugRunFlag')
                : undefined
          }
          checked={state.debug}
          disabled={busy}
          onChange={(v) => void change({ debug: v })}
        />
      )}
      {error && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t('settings.desktopApp.error')}
        </p>
      )}
      <DesktopAppLog />
    </div>
  )
}
