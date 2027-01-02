import { useCallback, useEffect, useState } from 'react'
import {
  type ClaudeHookState,
  fetchClaudeHookState,
  setClaudeHook,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { planLimitsErrorText } from '../utils/plan-limits'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { HintRow } from './row-hint'
import { Button } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Switch } from './ui/switch'

// Settings → Claude Code questions: Termote's hook in Claude Code's
// settings.json, so a question reaches the card as data. Turned on after a
// dialog naming what is written; turned off at any time. A pane's own
// Claude config dir is turned on only when confirmed here. Only a full
// device changes it, and only a signed-in browser turns it on. machine: the
// label of the machine open ('' or absent for this server).
export function ClaudeHookSection({ machine }: { machine?: string } = {}) {
  const { t, locale } = useT()
  const { listComma, sentenceGap } = LANGUAGES[locale]
  const [state, setState] = useState<ClaudeHookState | null>(null)
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notes, setNotes] = useState<string[]>([])

  const load = useCallback(() => {
    fetchClaudeHookState()
      .then(setState)
      .catch(() => setState(null))
  }, [])
  useEffect(() => load(), [load])

  const change = async (on: boolean, dirs: string[] = []) => {
    setBusy(true)
    setError(null)
    setNotes([])
    try {
      const r = await setClaudeHook(on, dirs)
      setState(r.state)
      setNotes(
        r.results
          .filter((x) => x.outcome === 'changed')
          .map((x) =>
            t('settings.claudeHook.changed', {
              name: visibleUnsafe(x.name ?? ''),
            }),
          ),
      )
    } catch (err) {
      setError(planLimitsErrorText(err, t))
      load()
    } finally {
      setBusy(false)
    }
  }

  if (!state) return null
  const full = state.full
  const offOnly = !full && !!state.browserOnly
  const machineName = machine ? visibleUnsafe(machine) : ''
  const named = (ds: ClaudeHookState['dirs']) =>
    ds
      .filter((d) => d.name)
      .map((d) => visibleUnsafe(d.name as string))
      .join(listComma)
  const on = state.enabled
  const dirs = named(state.dirs)
  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <HintRow
        className="flex items-center gap-3"
        title={t('settings.claudeHook')}
        desc={state.reason ? undefined : t('settings.claudeHookDesc')}
        note={
          <>
            {(state.reason || !full) && (
              <p className="m-0 text-[12px] text-fg-muted">
                {[
                  state.reason && t(`settings.claudeHook.${state.reason}`),
                  !full &&
                    t(
                      offOnly
                        ? 'settings.claudeHook.signInOnly'
                        : 'settings.claudeHook.fullOnly',
                    ),
                ]
                  .filter(Boolean)
                  .join(sentenceGap)}
              </p>
            )}
            {on && dirs && (
              <p className="m-0 break-words text-[12px] text-fg-muted">
                {t('settings.claudeHook.dirs', { dirs })}
              </p>
            )}
          </>
        }
      >
        <Switch
          label={t('settings.claudeHook')}
          checked={on}
          disabled={
            busy || (!state.available && !on) || (!full && !(offOnly && on))
          }
          onChange={(v) => (v ? setAsking(true) : void change(false))}
        />
      </HintRow>
      {full &&
        state.pendingDirs.map((d) => (
          <div key={d.key} className="flex items-center gap-3">
            <p className="m-0 min-w-0 flex-1 break-words text-[12px] text-fg-muted">
              {d.name
                ? t('settings.claudeHook.pending', {
                    dir: visibleUnsafe(d.name),
                  })
                : t('settings.claudeHook.pendingAnon')}
            </p>
            <Button
              variant="secondary"
              size="sm"
              disabled={busy}
              onClick={() => void change(true, [d.key])}
            >
              {t('settings.claudeHook.confirmDir')}
            </Button>
          </div>
        ))}
      {error && (
        <p role="alert" className="m-0 text-sm text-danger">
          {error}
        </p>
      )}
      {notes.map((n) => (
        <p key={n} role="status" className="m-0 text-sm text-fg-muted">
          {n}
        </p>
      ))}
      <ConfirmDialog
        isOpen={asking}
        title={t('settings.claudeHookConfirm.title')}
        confirmLabel={t('settings.claudeHookConfirm.confirm')}
        defaultAction="cancel"
        onCancel={() => setAsking(false)}
        onConfirm={() => {
          setAsking(false)
          void change(true)
        }}
      >
        <div className="flex flex-col gap-2" data-testid="claude-hook-consent">
          <p className="m-0">
            {t('settings.claudeHookConfirm.what', {
              dirs: dirs || '~/.claude',
            })}
            {machineName &&
              `${sentenceGap}${t('settings.claudeHookConfirm.machine', { machine: machineName })}`}
          </p>
          <p className="m-0">{t('settings.claudeHookConfirm.runs')}</p>
          <p className="m-0">{t('settings.claudeHookConfirm.undo')}</p>
        </div>
      </ConfirmDialog>
    </div>
  )
}
