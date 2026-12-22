import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { useMachineSupport } from '../contexts/open-machine-context'
import {
  type DispatchSettings,
  type DispatchState,
  fetchDispatch,
  RequestError,
  saveDispatch,
} from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { refusedByOlderMachine } from '../utils/machine-version'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { MachineTooOld } from './machine-too-old'
import { HintRow } from './row-hint'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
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

// How often the settings and the gate line are read again while the section is open
const GATE_REFRESH_MS = 15_000

const GATE_WORDS: Record<string, MessageKey> = {
  off: 'settings.dispatch.gate.off',
  unmeasured: 'settings.dispatch.gate.unmeasured',
  cpu: 'settings.dispatch.gate.cpu',
  memory: 'settings.dispatch.gate.memory',
  working: 'settings.dispatch.gate.working',
  plan: 'settings.dispatch.gate.plan',
}

// A field's text, and the saved value it was typed over
type Draft = Record<string, { text: string; from: number }>

// A field's text as a setting; not a whole number: the server refuses it
const typed = (v: string) => {
  const n = Number(v)
  return Number.isInteger(n) ? n : Number.NaN
}

const sameSettings = (a: DispatchSettings, b: DispatchSettings) =>
  a.enabled === b.enabled && FIELDS.every((f) => a[f.key] === b[f.key])

// The server's own refusal of a save. Anything else does not tell whether it
// went through: no answer (a timeout, a lost network), a machine that stopped
// answering, or a proxy's error page.
const isRefusal = (err: unknown): err is RequestError =>
  err instanceof RequestError &&
  err.code !== 'machine_maybe_sent' &&
  (!!err.code || err.status < 500)

interface Props {
  // The label of the machine open, whose settings these are ('' or absent
  // for this server)
  machine?: string
  // Opens where a machine too old for this is updated
  onOpenUpdates?: () => void
}

// Settings → Automation: whether Termote starts the jobs whose run the user
// approved on its own, and how much room the machine must have first. This
// server's, or the open machine's: turning a machine's on asks first, by its
// name. Only a signed-in browser changes them. The gate line says what it
// reads now and why it waits.
export function DispatchSettingsSection({ machine, onOpenUpdates }: Props) {
  const { t } = useT()
  const id = useId()
  const support = useMachineSupport('bridgeRuns')
  const [state, setState] = useState<DispatchState | null>(null)
  // Why there is no state: a server without a dispatcher (a container), a
  // machine that answered as an older Termote does, or a failed read
  const [failed, setFailed] = useState<{
    kind: 'unavailable' | 'old' | 'error'
    text?: string
  } | null>(null)
  const [draft, setDraft] = useState<Draft>({})
  const [busy, setBusy] = useState(false)
  // unknown: a save got no answer and the settings could not be read back
  const [error, setError] = useState<{
    text: string
    unknown?: boolean
  } | null>(null)
  // The last refresh failed: what is shown may no longer hold
  const [stale, setStale] = useState(false)
  const [saved, setSaved] = useState(false)
  // The settings shown when the user turned a machine's on, until confirmed
  const [asking, setAsking] = useState<DispatchSettings | null>(null)
  // A read begun before a save must not undo what the save showed
  const seq = useRef(0)
  const shown = useRef<DispatchSettings | null>(null)

  // Shows s. The fields the user changed keep their text unless all is set,
  // and the value they were typed over, so a value saved elsewhere is told.
  const take = useCallback((s: DispatchState, all = false) => {
    const old = shown.current
    shown.current = s.settings
    setState(s)
    setStale(false)
    setDraft((d) =>
      Object.fromEntries(
        FIELDS.map((f) => {
          const now = s.settings[f.key]
          return [
            f.key,
            all || !old || d[f.key].text === String(old[f.key])
              ? { text: String(now), from: now }
              : d[f.key],
          ]
        }),
      ),
    )
  }, [])
  // Two first reads may overlap (the language changed): only the last counts
  const loadSeq = useRef(0)
  const load = useCallback(async () => {
    const at = ++loadSeq.current
    setFailed(null)
    try {
      const s = await fetchDispatch()
      if (at === loadSeq.current) take(s)
    } catch (err) {
      if (at !== loadSeq.current) return
      if (refusedByOlderMachine(err)) setFailed({ kind: 'old' })
      else if (err instanceof RequestError && err.code === 'jobs_unavailable')
        setFailed({ kind: 'unavailable' })
      else
        setFailed({
          kind: 'error',
          text:
            err instanceof RequestError ? serverErrorText(err, t) : undefined,
        })
    }
  }, [take, t])
  const loaded = state !== null
  const ready = support === 'ready'
  useEffect(() => {
    if (ready && !loaded) void load()
  }, [ready, loaded, load])
  // The gate moves with the machine's load, and the settings may change on
  // another device: read again while open
  useEffect(() => {
    if (!loaded) return
    const timer = setInterval(() => {
      const at = seq.current
      fetchDispatch()
        .then((s) => {
          if (at !== seq.current) return
          if (shown.current && !sameSettings(s.settings, shown.current))
            setSaved(false)
          take(s)
          // What an unanswered save left is known now
          setError((e) =>
            e?.unknown ? { text: t('settings.dispatch.reread') } : e,
          )
        })
        .catch(() => {
          if (at === seq.current) setStale(true)
        })
    }, GATE_REFRESH_MS)
    return () => clearInterval(timer)
  }, [loaded, take, t])

  if (support === 'old' || failed?.kind === 'old')
    return (
      <div className="px-4 py-2.5">
        <MachineTooOld onOpenUpdates={onOpenUpdates} />
      </div>
    )
  if (!state) {
    if (!failed) return null
    if (failed.kind === 'unavailable')
      return (
        <p className="m-0 px-4 py-2.5 text-[12px] text-fg-muted">
          {t('settings.dispatch.nativeOnly')}
        </p>
      )
    return (
      <div className="flex flex-wrap items-center gap-2 px-4 py-2.5 text-[12px]">
        <p role="alert" className="m-0 min-w-0 flex-1 text-danger">
          {failed.text ?? t('settings.dispatch.readFailed')}
        </p>
        <Button size="sm" onClick={() => void load()}>
          {t('settings.dispatch.retry')}
        </Button>
      </div>
    )
  }
  const can = state.canGrant
  const machineName = machine ? visibleUnsafe(machine) : ''
  // Saves next over the settings the user saw (was). fromDraft: next holds
  // the thresholds as typed (Save); the switch keeps the saved ones, so a
  // draft not valid yet never holds Automation on.
  const save = async (
    next: DispatchSettings,
    was: DispatchSettings,
    fromDraft: boolean,
  ) => {
    seq.current++
    setBusy(true)
    setError(null)
    setSaved(false)
    try {
      take(await saveDispatch(next, was), fromDraft)
      setSaved(true)
    } catch (err) {
      if (isRefusal(err)) {
        if (err.settings) take({ ...state, settings: err.settings })
        setError({ text: serverErrorText(err, t) })
      } else await readBack(next, fromDraft)
    } finally {
      seq.current++
      setBusy(false)
    }
  }
  // After a save not known to be made: what the server holds now
  const readBack = async (next: DispatchSettings, fromDraft: boolean) => {
    try {
      const s = await fetchDispatch()
      const done = sameSettings(s.settings, next)
      take(s, done && fromDraft)
      if (done) setSaved(true)
      else setError({ text: t('settings.dispatch.reread') })
    } catch {
      setError({ text: t('settings.dispatch.unknown'), unknown: true })
    }
  }
  const saveDraft = () => {
    const next = { ...state.settings }
    for (const f of FIELDS) next[f.key] = typed(draft[f.key].text)
    void save(next, state.settings, true)
  }
  const toggle = (on: boolean) => {
    if (on && machineName) setAsking(state.settings)
    else void save({ ...state.settings, enabled: on }, state.settings, false)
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
    (f) => draft[f.key].text !== String(state.settings[f.key]),
  )
  // A field being changed whose saved value moved under it
  const moved = (key: (typeof FIELDS)[number]['key']) =>
    draft[key].from !== state.settings[key] &&
    draft[key].text !== String(state.settings[key])
  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      {machineName && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.dispatch.machine', { machine: machineName })}
        </p>
      )}
      <HintRow
        className="flex items-center gap-3"
        title={t('settings.dispatch')}
        desc={t('settings.dispatchDesc')}
        note={
          !can ? (
            <p className="m-0 text-[12px] text-fg-muted">
              {t(
                machineName
                  ? 'settings.dispatch.browserOnlyMachine'
                  : 'settings.dispatch.browserOnly',
              )}
            </p>
          ) : undefined
        }
      >
        <Switch
          label={t('settings.dispatch')}
          checked={state.settings.enabled}
          disabled={!can || busy}
          onChange={toggle}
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
              value={draft[f.key].text}
              aria-describedby={
                moved(f.key) ? `${id}-${f.key}-moved` : undefined
              }
              disabled={!can || busy}
              onChange={(e) =>
                setDraft((d) => ({
                  ...d,
                  [f.key]: { ...d[f.key], text: e.target.value },
                }))
              }
              className={INPUT_CLASSES}
            />
            {moved(f.key) && (
              <p
                id={`${id}-${f.key}-moved`}
                className="m-0 text-[12px] text-warning"
              >
                {t('settings.dispatch.moved', { value: state.settings[f.key] })}
              </p>
            )}
          </div>
        ))}
      </div>
      {can && changed && (
        <div>
          <Button
            size="sm"
            variant="primary"
            disabled={busy}
            onClick={saveDraft}
          >
            {t('settings.dispatch.save')}
          </Button>
        </div>
      )}
      <p
        role="status"
        className={`m-0 text-[12px] ${!stale && (g.open || !g.enabled) ? 'text-fg-muted' : 'text-warning'}`}
      >
        {stale ? t('settings.dispatch.stale') : gate}
      </p>
      {!stale && g.planUnknown && g.enabled && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.dispatch.planUnknown')}
        </p>
      )}
      {!stale && g.planStale && g.enabled && (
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
          {error.text}
        </p>
      )}
      <ConfirmDialog
        isOpen={!!asking}
        title={t('settings.dispatch.confirm.title', { machine: machineName })}
        confirmLabel={t('settings.dispatch.confirm.ok')}
        defaultAction="cancel"
        onCancel={() => setAsking(null)}
        onConfirm={
          asking
            ? () => {
                setAsking(null)
                void save({ ...asking, enabled: true }, asking, false)
              }
            : undefined
        }
      >
        {t('settings.dispatch.confirm.body', { machine: machineName })}
      </ConfirmDialog>
    </div>
  )
}
