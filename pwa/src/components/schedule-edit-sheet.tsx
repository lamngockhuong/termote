import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { useOpenMachine } from '../contexts/open-machine-context'
import {
  previewSchedule,
  REQUEST_TIMEOUT_MS,
  RequestError,
  type Schedule,
  type ScheduleInput,
  type ScheduleList,
  type ScheduleProposal,
  type ScheduleRun,
  type StartAgentKind,
} from '../hooks/use-mux-api'
import { saveSchedule, scheduleById } from '../hooks/use-schedules'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { SessionGroup } from '../types/session'
import { agentModeOf } from '../utils/agent-modes'
import { workspaceName } from '../utils/jobs'
import { scheduleTime } from '../utils/schedules'
import { serverErrorText } from '../utils/server-error'
import { newEntryId, UnansweredSave } from '../utils/settled-save'
import { markHidden, visibleUnsafe } from '../utils/unsafe-chars'
import { isRunKind, RunConfigFields } from './run-config-fields'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

// What the sheet edits: a schedule (enable: the switch of one not approved as
// it is was turned, so the save turns it on or off too), an agent's proposal,
// or nothing (a new schedule)
export type ScheduleDraftSource =
  | { schedule: Schedule; enable?: boolean }
  | { proposal: ScheduleProposal }
  | null

interface Props {
  source: ScheduleDraftSource
  // The workspaces a schedule can be given: the open ones not hidden here
  groups: readonly SessionGroup[]
  // Every workspace, hidden ones under a common name: the one a schedule
  // or a proposal holds is named from these
  named: readonly SessionGroup[]
  // This browser may save (signed in to the server the page came from) and the server may
  // change the schedules (not saved by a newer Termote)
  canGrant: boolean
  readOnly: boolean
  // Termote's preamble for the jobs a run makes (shown read only)
  preamble?: ScheduleList['preamble']
  // Each open workspace's main checkout, where a run without a worktree works
  checkouts?: ScheduleList['checkouts']
  onClose: () => void
}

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
  if (err instanceof UnansweredSave)
    return t(err.listRead ? 'jobs.save.missing' : 'jobs.save.unknown')
  if (!(err instanceof RequestError)) return t('jobs.schedules.failed')
  if (err.code === 'schedule_invalid' && err.message)
    return t('jobs.schedules.form.invalid', {
      reason: visibleUnsafe(err.message),
    })
  return serverErrorText(err, t)
}

// A read's result carries the expression and zone it was read for: shown
// only while they are still the ones typed
type Preview =
  | { state: 'idle' }
  | { state: 'loading' }
  | { state: 'ok'; times: string[]; key: string }
  | { state: 'error'; text: string; key: string }

// Adds a schedule, changes one or applies an agent's proposal: its title,
// workspace, when it runs (a cron expression in a time zone, with its next
// runs read from the server as it is typed), the prompt and the run it
// starts. Saving approves it, so only a browser signed in to the server the
// page came from saves, on a machine too; any other reads it.
export function ScheduleEditSheet({
  source,
  groups,
  named,
  canGrant,
  readOnly,
  preamble,
  checkouts,
  onClose,
}: Props) {
  const { t, locale } = useT()
  const ids = useId()
  const titleRef = useRef<HTMLInputElement>(null)
  const opened = source && 'schedule' in source ? source.schedule : null
  const enable = source && 'schedule' in source ? source.enable : undefined
  const proposal = source && 'proposal' in source ? source.proposal : null
  // The schedule as the save changes it: the one opened, or the one read
  // again after it changed meanwhile, once the user chose to save over it
  const [schedule, setSchedule] = useState(opened)
  // It changed since it was read: the draft stays, this is what it is now
  const [changed, setChanged] = useState<Schedule | null>(null)
  const base = opened ?? proposal
  const run = base?.run
  const startKind = run && isRunKind(run.kind) ? run.kind : 'claude'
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
  const machine = useOpenMachine()
  // A new one's id, the same for every try, and whether one of them got no
  // answer: it may be saved already
  const [newId] = useState(newEntryId)
  const again = useRef(false)
  const [saving, setSaving] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  const canSave = canGrant && !readOnly
  // Still shown: a save that ends after the sheet closed closes nothing
  // (another editor may be open by then)
  const shown = useRef(true)
  useEffect(() => {
    shown.current = true
    return () => {
      shown.current = false
    }
  }, [])

  // The next runs, read once typing pauses; a read begun before is dropped,
  // and one that takes longer than REQUEST_TIMEOUT_MS says it failed
  const previewKey = `${cron.trim()}\n${timezone.trim()}`
  useEffect(() => {
    const [c, tz] = previewKey.split('\n')
    if (!c || !tz) {
      setPreview({ state: 'idle' })
      return
    }
    const abort = new AbortController()
    let deadline: ReturnType<typeof setTimeout> | undefined
    let timedOut = false
    const timer = setTimeout(() => {
      setPreview({ state: 'loading' })
      deadline = setTimeout(() => {
        timedOut = true
        abort.abort()
      }, REQUEST_TIMEOUT_MS)
      previewSchedule(c, tz, abort.signal).then(
        (times) => {
          clearTimeout(deadline)
          if (!abort.signal.aborted)
            setPreview({ state: 'ok', times, key: previewKey })
        },
        (err) => {
          clearTimeout(deadline)
          if (timedOut || !abort.signal.aborted)
            setPreview({
              state: 'error',
              text: timedOut
                ? t('jobs.schedules.failed')
                : scheduleErrorText(err, t),
              key: previewKey,
            })
        },
      )
    }, PREVIEW_DELAY_MS)
    return () => {
      clearTimeout(timer)
      clearTimeout(deadline)
      abort.abort()
    }
  }, [previewKey, t])
  // A result read for what was typed before is no result yet
  const shownPreview: Preview =
    (preview.state === 'ok' || preview.state === 'error') &&
    preview.key !== previewKey
      ? { state: 'loading' }
      : preview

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
  // A schedule whose repository is open nowhere now (closed before or
  // while editing) keeps it with no workspace picked; anything new runs
  // in the workspace picked
  const keepsRepo =
    !!schedule &&
    !(schedule.workspace && named.some((g) => g.id === schedule.workspace))

  const lines = prompt.split('\n')
  const bang = lines.filter((l) => l.trimStart().startsWith('!')).length
  // The field shows none of these, yet saving approves them too
  const hidden = lines.map(markHidden).filter((l) => l.count > 0)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!canSave || saving) return
    if (!pickedWorkspace && !keepsRepo) {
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
      ...(schedule && { enabled: enable ?? schedule.enabled }),
    }
    setSaving(true)
    setProblem(null)
    setChanged(null)
    try {
      await saveSchedule(
        input,
        schedule ?? {
          id: newId,
          again: again.current,
          ...(proposal && { proposal: proposal.id }),
        },
      )
      if (shown.current) onClose()
    } catch (err) {
      if (!shown.current) return
      if (err instanceof UnansweredSave) again.current = true
      const now =
        err instanceof RequestError && err.code === 'schedule_changed'
          ? scheduleById(schedule?.id ?? newId)
          : undefined
      if (now && !schedule) {
        // An earlier try was saved, with another draft: this one changes it
        setSchedule(now)
        setProblem(t('jobs.save.savedBefore'))
      } else if (now && now.updated !== schedule?.updated) setChanged(now)
      else setProblem(scheduleErrorText(err, t))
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
        {proposal && !schedule && (
          <p role="status" className={HINT}>
            {t('jobs.schedules.form.proposalHint')}
            {proposal.from && ` ${t('jobs.schedules.proposal.from')}`}
          </p>
        )}
        {enable !== undefined && (
          <p role="status" className="m-0 text-[12px] text-warning">
            {t(
              enable
                ? 'jobs.schedules.form.turnOn'
                : 'jobs.schedules.form.turnOff',
            )}
          </p>
        )}
        {machine.label && (
          <p className={HINT}>
            {t('jobs.schedules.form.onMachine', {
              machine: visibleUnsafe(machine.label),
            })}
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
            {schedule && keepsRepo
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
          {shownPreview.state === 'loading' && (
            <p className="m-0 mt-1 text-fg-muted">
              {t('jobs.schedules.form.previewLoading')}
            </p>
          )}
          {shownPreview.state === 'error' && (
            <p className="m-0 mt-1 text-danger">{shownPreview.text}</p>
          )}
          {shownPreview.state === 'ok' && (
            <ol className="m-0 mt-1 list-none p-0">
              {shownPreview.times.map((time) => (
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
        {hidden.length > 0 && (
          <div className="flex flex-col gap-1 text-[12px]">
            <span className="text-danger">
              {t('jobs.schedules.form.hiddenChars', {
                count: hidden.reduce((n, l) => n + l.count, 0),
              })}
            </span>
            <pre className="m-0 max-h-24 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-1.5 font-term text-[11px] text-danger ui-terminal:bg-bg">
              {hidden.map((l) => `${l.text}\n`).join('')}
            </pre>
          </div>
        )}
        <RunConfigFields
          ids={ids}
          kind={kind}
          onKind={(k) => {
            setKind(k)
            setMode(agentModeOf(k, mode))
          }}
          mode={mode}
          onMode={setMode}
          branch={branch}
          onBranch={setBranch}
          base={{ value: baseRef, onChange: setBaseRef }}
          branchHint={t('jobs.schedules.form.branchHint')}
          setup={setup}
          onSetup={setSetup}
          folder={
            pickedWorkspace ? checkouts?.[pickedWorkspace] : schedule?.checkout
          }
          preamble={preamble}
          prompt={prompt}
        />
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
        {changed && (
          <div
            role="alert"
            className="flex flex-col gap-1.5 rounded-control border border-warning/40 bg-warning/5 px-2.5 py-2 text-[12px]"
          >
            <p className="m-0">{t('jobs.schedules.form.changed')}</p>
            <p className="m-0 break-all font-term text-[11px] text-fg-muted">
              {visibleUnsafe(changed.title)}
              {' · '}
              {t('jobs.schedules.when', {
                repo: visibleUnsafe(changed.repoLabel),
                cron: visibleUnsafe(changed.cron),
                timezone: visibleUnsafe(changed.timezone),
              })}
              {' · '}
              {t(
                changed.enabled
                  ? 'jobs.schedules.form.changedOn'
                  : 'jobs.schedules.form.changedOff',
              )}
            </p>
            <p className="m-0 line-clamp-3 whitespace-pre-wrap break-words text-fg-muted">
              {visibleUnsafe(changed.prompt)}
            </p>
            <div className="flex">
              <Button
                size="sm"
                onClick={() => {
                  setSchedule(changed)
                  setChanged(null)
                }}
              >
                {t('jobs.schedules.form.changedReplace')}
              </Button>
            </div>
          </div>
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
