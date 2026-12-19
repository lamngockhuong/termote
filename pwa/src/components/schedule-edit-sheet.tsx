import { ShieldAlert } from 'lucide-react'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { agentLabel } from '../chat-agents'
import {
  previewSchedule,
  RequestError,
  type Schedule,
  type ScheduleInput,
  type ScheduleProposal,
  type ScheduleRun,
  type StartAgentKind,
} from '../hooks/use-mux-api'
import { saveSchedule } from '../hooks/use-schedules'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { SessionGroup } from '../types/session'
import { AGENT_MODES, agentModeInfo, agentModeOf } from '../utils/agent-modes'
import { workspaceName } from '../utils/jobs'
import { scheduleTime } from '../utils/schedules'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

// What the sheet edits: a schedule, an agent's proposal, or nothing (a new
// schedule)
export type ScheduleDraftSource =
  | { schedule: Schedule }
  | { proposal: ScheduleProposal }
  | null

interface Props {
  source: ScheduleDraftSource
  // The workspaces a schedule can be given: the open ones not hidden here
  groups: readonly SessionGroup[]
  // Every workspace, hidden ones under a common name: the one a schedule
  // or a proposal holds is named from these
  named: readonly SessionGroup[]
  // This browser may save (signed in to this server) and the server may
  // change the schedules (not saved by a newer Termote)
  canGrant: boolean
  readOnly: boolean
  onClose: () => void
}

const KINDS: readonly StartAgentKind[] = ['claude', 'codex', 'opencode']

// The server's own bounds (scheduleKeep, maxScheduleKeep)
const DEFAULT_KEEP = 5
const MAX_KEEP = 50

// How long the form waits after a keystroke before asking for the next runs
export const PREVIEW_DELAY_MS = 400

const FIELD =
  'w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60'
const LINE = `${FIELD} h-9 pointer-coarse:h-touch`
const AREA = `${FIELD} min-h-24 py-2 font-term text-[13px]`
const LABEL = 'text-sm text-fg-muted'
const HINT = 'm-0 text-[12px] text-fg-muted'

const isKind = (k: string): k is StartAgentKind =>
  (KINDS as readonly string[]).includes(k)

// This device's time zone, the default of a new schedule
export function localTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

// What a refusal tells the user. schedule_invalid comes with the server's
// own sentence on what is wrong, safe to show.
export function scheduleErrorText(
  err: unknown,
  t: Translate<MessageKey>,
): string {
  if (!(err instanceof RequestError)) return t('jobs.schedules.failed')
  if (err.code === 'schedule_invalid' && err.message)
    return t('jobs.schedules.form.invalid', {
      reason: visibleUnsafe(err.message),
    })
  return serverErrorText(err, t)
}

type Preview =
  | { state: 'idle' }
  | { state: 'loading' }
  | { state: 'ok'; times: string[] }
  | { state: 'error'; text: string }

// Adds a schedule, changes one or applies an agent's proposal: its title,
// workspace, when it runs (a cron expression in a time zone, with its next
// runs read from the server as it is typed), the prompt and the run it
// starts. Saving approves it, so only a browser signed in to this server
// saves; any other reads it.
export function ScheduleEditSheet({
  source,
  groups,
  named,
  canGrant,
  readOnly,
  onClose,
}: Props) {
  const { t, locale } = useT()
  const ids = useId()
  const titleRef = useRef<HTMLInputElement>(null)
  const schedule = source && 'schedule' in source ? source.schedule : null
  const proposal = source && 'proposal' in source ? source.proposal : null
  const base = schedule ?? proposal
  const run = base?.run
  const startKind = run && isKind(run.kind) ? run.kind : 'claude'
  const [title, setTitle] = useState(base?.title ?? '')
  const [workspace, setWorkspace] = useState(base?.workspace ?? '')
  const [cron, setCron] = useState(base?.cron ?? '')
  const [timezone, setTimezone] = useState(base?.timezone || localTimezone())
  const [prompt, setPrompt] = useState(base?.prompt ?? '')
  const [kind, setKind] = useState<StartAgentKind>(startKind)
  const [mode, setMode] = useState(agentModeOf(startKind, run?.mode))
  const [branch, setBranch] = useState(run?.branch ?? '')
  const [baseRef, setBaseRef] = useState(run?.base ?? '')
  const [setup, setSetup] = useState(run?.setup !== 'none')
  const [keep, setKeep] = useState(String(base?.keep || DEFAULT_KEEP))
  const [preview, setPreview] = useState<Preview>({ state: 'idle' })
  const [saving, setSaving] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  const canSave = canGrant && !readOnly

  // The next runs, read once typing pauses; a read begun before is dropped
  useEffect(() => {
    const c = cron.trim()
    const tz = timezone.trim()
    if (!c || !tz) {
      setPreview({ state: 'idle' })
      return
    }
    const abort = new AbortController()
    const timer = setTimeout(() => {
      setPreview({ state: 'loading' })
      previewSchedule(c, tz, abort.signal).then(
        (times) => {
          if (!abort.signal.aborted) setPreview({ state: 'ok', times })
        },
        (err) => {
          if (!abort.signal.aborted)
            setPreview({ state: 'error', text: scheduleErrorText(err, t) })
        },
      )
    }, PREVIEW_DELAY_MS)
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [cron, timezone, t])

  // The workspace held, when it is not one to pick (hidden here): kept,
  // under the name it shows. One not open is no choice at all.
  const options = groups.map((g) => g.id)
  if (
    workspace &&
    !options.includes(workspace) &&
    named.some((g) => g.id === workspace)
  )
    options.push(workspace)
  const pickedWorkspace = options.includes(workspace) ? workspace : ''

  const modeInfo = agentModeInfo(kind, mode)
  const lines = prompt.split('\n')
  const bang = lines.filter((l) => l.trimStart().startsWith('!')).length

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!canSave || saving) return
    // A schedule whose repository is not open keeps it with none picked;
    // anything else runs in the workspace picked
    if (!pickedWorkspace && !(schedule && !schedule.workspace)) {
      setProblem(t('errors.schedule_no_repo'))
      return
    }
    const keepN = Number(keep)
    if (!Number.isInteger(keepN) || keepN < 1 || keepN > MAX_KEEP) {
      setProblem(t('jobs.schedules.form.keepInvalid'))
      return
    }
    const b = branch.trim()
    const r: ScheduleRun = {
      kind,
      ...(mode !== 'default' && { mode }),
      ...(b && { branch: b }),
      ...(b && baseRef.trim() && { base: baseRef.trim() }),
      setup: b && !setup ? 'none' : 'full',
    }
    const input: ScheduleInput = {
      title: title.trim(),
      cron: cron.trim(),
      timezone: timezone.trim(),
      workspace: pickedWorkspace,
      prompt,
      run: r,
      keep: keepN,
      ...(schedule && { enabled: schedule.enabled }),
    }
    setSaving(true)
    setProblem(null)
    try {
      await saveSchedule(input, schedule ?? undefined, proposal?.id)
      onClose()
    } catch (err) {
      setProblem(scheduleErrorText(err, t))
      setSaving(false)
    }
  }

  const heading = schedule
    ? t('jobs.schedules.form.editTitle', {
        title: visibleUnsafe(schedule.title),
      })
    : proposal
      ? t('jobs.schedules.form.proposalTitle')
      : t('jobs.schedules.form.newTitle')

  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={heading}
      focusOnOpen={() => titleRef.current?.focus()}
    >
      <form
        onSubmit={submit}
        className="flex flex-col gap-2 overflow-y-auto p-4"
        noValidate
      >
        {proposal && (
          <p role="status" className={HINT}>
            {t('jobs.schedules.form.proposalHint')}
          </p>
        )}
        <label htmlFor={`${ids}-title`} className={LABEL}>
          {t('jobs.schedules.form.titleLabel')}
        </label>
        <input
          ref={titleRef}
          id={`${ids}-title`}
          type="text"
          value={title}
          autoComplete="off"
          onChange={(e) => setTitle(e.target.value)}
          className={LINE}
        />
        <label htmlFor={`${ids}-workspace`} className={LABEL}>
          {t('jobs.schedules.form.workspaceLabel')}
        </label>
        <select
          id={`${ids}-workspace`}
          value={pickedWorkspace}
          aria-describedby={`${ids}-workspace-hint`}
          onChange={(e) => setWorkspace(e.target.value)}
          className={LINE}
        >
          <option value="">
            {schedule && !schedule.workspace
              ? t('jobs.schedules.form.workspaceKeep', {
                  repo: visibleUnsafe(schedule.repoLabel),
                })
              : t('jobs.schedules.form.workspacePick')}
          </option>
          {options.map((id) => (
            <option key={id} value={id}>
              {workspaceName(id, named)}
            </option>
          ))}
        </select>
        <p id={`${ids}-workspace-hint`} className={HINT}>
          {t('jobs.schedules.form.workspaceHint')}
        </p>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,12rem),1fr))] gap-2">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-cron`} className={LABEL}>
              {t('jobs.schedules.form.cronLabel')}
            </label>
            <input
              id={`${ids}-cron`}
              type="text"
              value={cron}
              autoComplete="off"
              spellCheck={false}
              placeholder="0 9 * * 1-5"
              aria-describedby={`${ids}-cron-hint`}
              onChange={(e) => setCron(e.target.value)}
              className={`${LINE} font-term`}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-tz`} className={LABEL}>
              {t('jobs.schedules.form.timezoneLabel')}
            </label>
            <input
              id={`${ids}-tz`}
              type="text"
              value={timezone}
              autoComplete="off"
              spellCheck={false}
              onChange={(e) => setTimezone(e.target.value)}
              className={LINE}
            />
          </div>
        </div>
        <p id={`${ids}-cron-hint`} className={HINT}>
          {t('jobs.schedules.form.cronHint')}
        </p>
        <section
          aria-label={t('jobs.schedules.form.preview')}
          aria-live="polite"
          className="rounded-control border border-border px-3 py-2 text-[12px]"
        >
          <h4 className="m-0 text-[12px] font-semibold text-fg-muted">
            {t('jobs.schedules.form.preview')}
          </h4>
          {preview.state === 'loading' && (
            <p className="m-0 mt-1 text-fg-muted">
              {t('jobs.schedules.form.previewLoading')}
            </p>
          )}
          {preview.state === 'error' && (
            <p className="m-0 mt-1 text-danger">{preview.text}</p>
          )}
          {preview.state === 'ok' && (
            <ol className="m-0 mt-1 list-none p-0">
              {preview.times.map((time) => (
                <li key={time}>
                  {scheduleTime(time, timezone.trim(), locale)}
                </li>
              ))}
            </ol>
          )}
        </section>
        <label htmlFor={`${ids}-prompt`} className={LABEL}>
          {t('jobs.schedules.form.promptLabel')}
        </label>
        <textarea
          id={`${ids}-prompt`}
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          className={AREA}
        />
        {bang > 0 && (
          <div className="flex flex-col gap-1 text-[12px]">
            <span className="text-danger">
              {t('jobs.run.bangLines', { count: bang })}
            </span>
            <pre className="m-0 max-h-24 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-1.5 font-term text-[11px] text-danger ui-terminal:bg-bg">
              {lines
                .filter((l) => l.trimStart().startsWith('!'))
                .map((l) => `${visibleUnsafe(l)}\n`)
                .join('')}
            </pre>
          </div>
        )}
        <div className="grid grid-cols-2 gap-2">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-kind`} className={LABEL}>
              {t('jobs.schedules.form.kindLabel')}
            </label>
            <select
              id={`${ids}-kind`}
              value={kind}
              onChange={(e) => {
                const k = e.target.value as StartAgentKind
                setKind(k)
                setMode(agentModeOf(k, mode))
              }}
              className={LINE}
            >
              {KINDS.map((k) => (
                <option key={k} value={k}>
                  {agentLabel(k)}
                </option>
              ))}
            </select>
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-mode`} className={LABEL}>
              {t('jobs.schedules.form.modeLabel')}
            </label>
            <select
              id={`${ids}-mode`}
              value={modeInfo.mode}
              onChange={(e) => setMode(e.target.value)}
              className={LINE}
            >
              {AGENT_MODES[kind].map((m) => (
                <option key={m.mode} value={m.mode}>
                  {t(m.label)}
                </option>
              ))}
            </select>
          </div>
        </div>
        {modeInfo.loosens && (
          <p
            role="status"
            className="m-0 flex items-start gap-1.5 text-[12px] text-warning"
          >
            <ShieldAlert
              size={14}
              aria-hidden="true"
              className="mt-px shrink-0"
            />
            <span>{t('jobs.run.loosens')}</span>
          </p>
        )}
        <div className="grid grid-cols-2 gap-2">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-branch`} className={LABEL}>
              {t('jobs.schedules.form.branchLabel')}
            </label>
            <input
              id={`${ids}-branch`}
              type="text"
              value={branch}
              autoComplete="off"
              spellCheck={false}
              aria-describedby={`${ids}-branch-hint`}
              onChange={(e) => setBranch(e.target.value)}
              className={`${LINE} font-term`}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-base`} className={LABEL}>
              {t('jobs.schedules.form.baseLabel')}
            </label>
            <input
              id={`${ids}-base`}
              type="text"
              value={baseRef}
              autoComplete="off"
              spellCheck={false}
              disabled={!branch.trim()}
              onChange={(e) => setBaseRef(e.target.value)}
              className={`${LINE} font-term`}
            />
          </div>
        </div>
        <p id={`${ids}-branch-hint`} className={HINT}>
          {t('jobs.schedules.form.branchHint')}
        </p>
        {branch.trim() && (
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={setup}
              onChange={(e) => setSetup(e.target.checked)}
            />
            {t('jobs.schedules.form.setupLabel')}
          </label>
        )}
        <label htmlFor={`${ids}-keep`} className={LABEL}>
          {t('jobs.schedules.form.keepLabel')}
        </label>
        <input
          id={`${ids}-keep`}
          type="number"
          inputMode="numeric"
          min={1}
          max={MAX_KEEP}
          step={1}
          value={keep}
          aria-describedby={`${ids}-keep-hint`}
          onChange={(e) => setKeep(e.target.value)}
          className={`${LINE} max-w-32`}
        />
        <p id={`${ids}-keep-hint`} className={HINT}>
          {t('jobs.schedules.form.keepHint')}
        </p>
        <p className={HINT}>
          {canSave
            ? t('jobs.schedules.form.approves')
            : readOnly
              ? t('jobs.schedules.readOnly')
              : t('jobs.schedules.userOnly')}
        </p>
        {problem && (
          <p role="alert" className="m-0 text-sm text-danger">
            {problem}
          </p>
        )}
        <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          {canSave && (
            <Button type="submit" variant="primary" disabled={saving}>
              {t('jobs.schedules.form.save')}
            </Button>
          )}
        </div>
      </form>
    </Sheet>
  )
}
