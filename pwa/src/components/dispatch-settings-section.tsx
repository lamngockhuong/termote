import { useCallback, useEffect, useId, useState } from 'react'
import {
  type DispatchSettings,
  type DispatchState,
  fetchDispatch,
  RequestError,
  saveDispatch,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { serverErrorText } from '../utils/server-error'
import { HintRow } from './row-hint'
import { Button } from './ui/button'
import { Switch } from './ui/switch'

const INPUT_CLASSES =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-50'

// The thresholds, their words and bounds (the server's own)
const FIELDS: readonly {
  key: Exclude<keyof DispatchSettings, 'enabled'>
  label: MessageKey
  min: number
  max: number
}[] = [
  { key: 'maxWorking', label: 'settings.dispatch.maxWorking', min: 1, max: 8 },
  { key: 'cpuPercent', label: 'settings.dispatch.cpu', min: 10, max: 100 },
  { key: 'memPercent', label: 'settings.dispatch.memory', min: 10, max: 100 },
  { key: 'planPercent', label: 'settings.dispatch.plan', min: 10, max: 100 },
]

const GATE_WORDS: Record<string, MessageKey> = {
  off: 'settings.dispatch.gate.off',
  unmeasured: 'settings.dispatch.gate.unmeasured',
  cpu: 'settings.dispatch.gate.cpu',
  memory: 'settings.dispatch.gate.memory',
  working: 'settings.dispatch.gate.working',
  plan: 'settings.dispatch.gate.plan',
}

// Settings → Automation: whether Termote starts the jobs whose run the user
// approved on its own, and how much room the machine must have first. This
// server's own (never a machine's); only a browser signed in to it changes
// them. The gate line says what it reads now and why it waits.
export function DispatchSettingsSection() {
  const { t } = useT()
  const id = useId()
  const [state, setState] = useState<DispatchState | null>(null)
  const [draft, setDraft] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  const take = useCallback((s: DispatchState) => {
    setState(s)
    setDraft(
      Object.fromEntries(FIELDS.map((f) => [f.key, String(s.settings[f.key])])),
    )
  }, [])
  useEffect(() => {
    fetchDispatch()
      .then(take)
      .catch(() => setState(null))
  }, [take])

  if (!state) return null
  const can = state.canGrant
  const save = async (enabled: boolean) => {
    const next: DispatchSettings = { ...state.settings, enabled }
    for (const f of FIELDS) {
      const n = Number(draft[f.key])
      next[f.key] = Number.isInteger(n) ? n : Number.NaN
    }
    setBusy(true)
    setError(null)
    setSaved(false)
    try {
      take(await saveDispatch(next))
      setSaved(true)
    } catch (err) {
      setError(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('settings.dispatch.failed'),
      )
    } finally {
      setBusy(false)
    }
  }
  const g = state.gate
  const gate = g.open
    ? t('settings.dispatch.gate.open')
    : t(GATE_WORDS[g.reason ?? ''] ?? 'settings.dispatch.gate.closed', {
        cpu: g.cpu ?? 0,
        mem: g.mem ?? 0,
        working: g.working,
        plan: g.plan ?? 0,
      })
  const changed = FIELDS.some(
    (f) => draft[f.key] !== String(state.settings[f.key]),
  )
  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <HintRow
        className="flex items-center gap-3"
        title={t('settings.dispatch')}
        desc={t('settings.dispatchDesc')}
        note={
          !can ? (
            <p className="m-0 text-[12px] text-fg-muted">
              {t('settings.dispatch.browserOnly')}
            </p>
          ) : undefined
        }
      >
        <Switch
          label={t('settings.dispatch')}
          checked={state.settings.enabled}
          disabled={!can || busy}
          onChange={(on) => void save(on)}
        />
      </HintRow>
      <div className="grid grid-cols-2 gap-3">
        {FIELDS.map((f) => (
          <div key={f.key} className="flex flex-col gap-1">
            <label
              htmlFor={`${id}-${f.key}`}
              className="text-[12px] text-fg-muted"
            >
              {t(f.label)}
            </label>
            <input
              id={`${id}-${f.key}`}
              type="number"
              inputMode="numeric"
              min={f.min}
              max={f.max}
              step={1}
              value={draft[f.key]}
              disabled={!can || busy}
              onChange={(e) =>
                setDraft((d) => ({ ...d, [f.key]: e.target.value }))
              }
              className={INPUT_CLASSES}
            />
          </div>
        ))}
      </div>
      {can && changed && (
        <div>
          <Button
            size="sm"
            variant="primary"
            disabled={busy}
            onClick={() => void save(state.settings.enabled)}
          >
            {t('settings.dispatch.save')}
          </Button>
        </div>
      )}
      <p
        role="status"
        className={`m-0 text-[12px] ${g.open || !g.enabled ? 'text-fg-muted' : 'text-warning'}`}
      >
        {gate}
      </p>
      {g.planUnknown && g.enabled && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.dispatch.planUnknown')}
        </p>
      )}
      {g.planStale && g.enabled && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.dispatch.planStale')}
        </p>
      )}
      {saved && !error && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.dispatch.saved')}
        </p>
      )}
      {error && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {error}
        </p>
      )}
    </div>
  )
}
