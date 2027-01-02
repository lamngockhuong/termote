import { useCallback, useEffect, useState } from 'react'
import { agentLabel } from '../chat-agents'
import {
  fetchPlanLimits,
  type PlanLimitsStatus,
  setPlanLimitsConsent,
  setPlanLimitsStatusline,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { formatAgo } from '../utils/format-ago'
import { planLimitsDocsUrl, planLimitsErrorText } from '../utils/plan-limits'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { HintRow } from './row-hint'
import { ConfirmDialog } from './ui/confirm-dialog'
import { Switch } from './ui/switch'

const OS_NAME: Record<string, string> = {
  linux: 'Linux',
  darwin: 'macOS',
  windows: 'Windows',
}

// Settings → Usage → Plan limits, the server's part: reading the agents' sign-ins
// (asked through a dialog that lists every place read and the risks) and
// Claude's status line as a source (asked through a dialog naming the
// settings.json changed). Only a full device changes either; a view-only
// one sees them as they are. machine: the label of the machine open, whose
// plan limits these are ('' or absent for this server).
export function PlanLimitsSection({ machine }: { machine?: string } = {}) {
  const { t, locale } = useT()
  const { colon, listComma, sentenceGap, parens } = LANGUAGES[locale]
  const [open, close] = parens
  const [status, setStatus] = useState<PlanLimitsStatus | null>(null)
  const [asking, setAsking] = useState<'consent' | 'statusline' | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notes, setNotes] = useState<string[]>([])

  const load = useCallback(() => {
    fetchPlanLimits()
      .then(setStatus)
      .catch(() => setStatus(null))
  }, [])
  useEffect(() => load(), [load])

  const fail = (err: unknown) => setError(planLimitsErrorText(err, t))

  const setConsent = async (on: boolean) => {
    setBusy(true)
    setError(null)
    try {
      setStatus(await setPlanLimitsConsent(on))
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  const setStatusline = async (on: boolean) => {
    setBusy(true)
    setError(null)
    setNotes([])
    try {
      const results = await setPlanLimitsStatusline(on)
      setNotes(
        results
          .filter((r) => r.outcome === 'changed')
          .map((r) =>
            t('settings.planLimitsStatusline.changed', {
              name: visibleUnsafe(r.name ?? ''),
            }),
          ),
      )
      load()
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  if (!status) return null
  const full = status.full
  // A full client that is not a signed-in browser turns things off only.
  const offOnly = !full && !!status.browserOnly
  const os = OS_NAME[status.os] ?? status.os
  const machineName = machine ? visibleUnsafe(machine) : ''
  const statuslineOn = status.statusline.installed.length > 0
  const reason = status.statusline.reason
  const claudeDirs = status.consent.dirs
    .filter((d) => d.agent === 'claude' && d.name)
    .map((d) => d.name as string)
  const lastAt = status.statusline.lastAt
    ? Date.parse(status.statusline.lastAt)
    : Number.NaN
  return (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      {machineName && (
        <p
          className="m-0 text-[12px] text-fg-muted"
          data-testid="plan-limits-machine"
        >
          {t('settings.planLimitsMachine', { machine: machineName })}
        </p>
      )}
      <HintRow
        className="flex items-center gap-3"
        title={t('settings.planLimitsRead')}
        desc={t('settings.planLimitsReadDesc')}
        note={
          full
            ? undefined
            : t(
                offOnly
                  ? machineName
                    ? 'settings.planLimitsSignInOnlyMachine'
                    : 'settings.planLimitsSignInOnly'
                  : machineName
                    ? 'settings.planLimitsFullOnlyMachine'
                    : 'settings.planLimitsFullOnly',
              )
        }
      >
        <Switch
          label={t('settings.planLimitsRead')}
          checked={status.consent.enabled}
          disabled={
            busy ||
            !status.consent.available ||
            (!full && !(offOnly && status.consent.enabled))
          }
          onChange={(on) =>
            on ? setAsking('consent') : void setConsent(false)
          }
        />
      </HintRow>
      <HintRow
        className="flex items-center gap-3"
        title={t('settings.planLimitsStatusline')}
        desc={reason ? undefined : t('settings.planLimitsStatuslineDesc')}
        note={
          [
            reason && t(`settings.planLimitsStatusline.${reason}`),
            statuslineOn &&
              Number.isFinite(lastAt) &&
              t('settings.planLimitsStatusline.lastAt', {
                ago: formatAgo(Math.max(0, Date.now() - lastAt), t),
              }),
          ]
            .filter(Boolean)
            .join(sentenceGap) || undefined
        }
      >
        <Switch
          label={t('settings.planLimitsStatusline')}
          checked={statuslineOn}
          disabled={
            busy ||
            (!status.statusline.available && !statuslineOn) ||
            (!full && !(offOnly && statuslineOn))
          }
          onChange={(on) =>
            on ? setAsking('statusline') : void setStatusline(false)
          }
        />
      </HintRow>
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
      <a
        href={planLimitsDocsUrl(locale)}
        target="_blank"
        rel="noreferrer"
        className="self-start text-[12px] text-accent underline-offset-2 hover:underline"
      >
        {t('settings.planLimitsDocs')}
      </a>
      <ConfirmDialog
        isOpen={asking === 'consent'}
        title={t('settings.planLimitsConsent.title')}
        confirmLabel={t('settings.planLimitsConsent.confirm')}
        defaultAction="cancel"
        onCancel={() => setAsking(null)}
        onConfirm={() => {
          setAsking(null)
          void setConsent(true)
        }}
      >
        <div className="flex flex-col gap-2" data-testid="plan-limits-consent">
          <p className="m-0">
            {machineName
              ? t('settings.planLimitsConsent.introMachine', {
                  os,
                  machine: machineName,
                })
              : t('settings.planLimitsConsent.intro', { os })}
          </p>
          <ul className="m-0 flex list-disc flex-col gap-1 pl-5">
            {(status.places ?? []).map((p) => (
              <li key={`${p.agent}-${p.where}`}>
                {agentLabel(p.agent)}
                {colon}
                <code>{visibleUnsafe(p.where)}</code>
                <span className="text-fg-subtle">
                  {open}
                  {p.fields}
                  {close}
                </span>
              </li>
            ))}
          </ul>
          <p className="m-0">{t('settings.planLimitsConsent.send')}</p>
          <p className="m-0 font-semibold text-fg">
            {t('settings.planLimitsConsent.risks')}
          </p>
          <ul className="m-0 flex list-disc flex-col gap-1 pl-5">
            <li>{t('settings.planLimitsConsent.risk.server')}</li>
            <li>{t('settings.planLimitsConsent.risk.api')}</li>
            <li>{t('settings.planLimitsConsent.risk.keychain')}</li>
            <li>{t('settings.planLimitsConsent.risk.panes')}</li>
          </ul>
          <a
            href={planLimitsDocsUrl(locale)}
            target="_blank"
            rel="noreferrer"
            className="self-start text-accent underline-offset-2 hover:underline"
          >
            {t('settings.planLimitsDocs')}
          </a>
        </div>
      </ConfirmDialog>
      <ConfirmDialog
        isOpen={asking === 'statusline'}
        title={t('settings.planLimitsStatuslineConfirm.title')}
        confirmLabel={t('settings.planLimitsStatuslineConfirm.confirm')}
        onCancel={() => setAsking(null)}
        onConfirm={() => {
          setAsking(null)
          void setStatusline(true)
        }}
      >
        {t('settings.planLimitsStatuslineConfirm.body', {
          dirs: claudeDirs.map((d) => visibleUnsafe(d)).join(listComma),
        })}
        {machineName &&
          `${sentenceGap}${t('settings.planLimitsStatuslineConfirm.machine', { machine: machineName })}`}
      </ConfirmDialog>
    </div>
  )
}
