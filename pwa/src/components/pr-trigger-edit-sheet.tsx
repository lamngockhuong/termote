import { ShieldAlert } from 'lucide-react'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { agentLabel } from '../chat-agents'
import {
  type PRTrigger,
  type PRTriggerInput,
  RequestError,
  type StartAgentKind,
} from '../hooks/use-mux-api'
import { prTriggerById, savePRTrigger } from '../hooks/use-pr-triggers'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { SessionGroup } from '../types/session'
import { AGENT_MODES, agentModeInfo, agentModeOf } from '../utils/agent-modes'
import { workspaceName } from '../utils/jobs'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

interface Props {
  // The trigger to change; none: a new one
  trigger: PRTrigger | null
  // The workspaces a trigger can be given: the open ones not hidden here
  groups: readonly SessionGroup[]
  // Every workspace, hidden ones under a common name: the one a trigger
  // holds is named from these
  named: readonly SessionGroup[]
  // This browser may save (signed in to this server) and the server may
  // change the triggers (not saved by a newer Termote)
  canGrant: boolean
  readOnly: boolean
  onClose: () => void
}

const KINDS: readonly StartAgentKind[] = ['claude', 'codex', 'opencode']

// A review's modes: never bypass, nor OpenCode's auto, which approves
// whatever its config does not deny: the agent runs the author's code
const reviewModes = (kind: StartAgentKind) =>
  AGENT_MODES[kind].filter(
    (m) => m.mode !== 'bypass' && !(kind === 'opencode' && m.mode === 'auto'),
  )

// mode when kind has it as a review's mode, else default
const reviewModeOf = (kind: StartAgentKind, mode: string | undefined) => {
  const m = agentModeOf(kind, mode)
  return reviewModes(kind).some((r) => r.mode === m) ? m : 'default'
}

// The server's own bounds (prQuietDefault, prQuietMost, prRoundsDefault,
// prRoundsMost, maxPRAuthors)
const DEFAULT_QUIET = 10
const MAX_QUIET = 24 * 60
const DEFAULT_ROUNDS = 5
const MAX_ROUNDS = 20
const MAX_AUTHORS = 50

// A new trigger's prompt; the server adds the pull request, its commit and
// how the review is posted after it
export const DEFAULT_PR_PROMPT =
  'Review the changes of this pull request: correctness, tests, security and readability. Name the file and line of each finding.'

// GitHub logins as an example, the same in every language
const LOGINS_EXAMPLE = 'octocat, hubot'

const FIELD =
  'w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60'
const LINE = `${FIELD} h-9 pointer-coarse:h-touch`
const AREA = `${FIELD} min-h-24 py-2 font-term text-[13px]`
const LABEL = 'text-sm text-fg-muted'
const HINT = 'm-0 text-[12px] text-fg-muted'

const isKind = (k: string): k is StartAgentKind =>
  (KINDS as readonly string[]).includes(k)

// The logins typed: split on commas and spaces, an '@' before one dropped
// (the server drops it too), each once whatever its case
export function parseLogins(text: string): string[] {
  const out: string[] = []
  for (const part of text.split(/[\s,]+/)) {
    const login = part.replace(/^@/, '')
    if (login && !out.some((o) => o.toLowerCase() === login.toLowerCase()))
      out.push(login)
  }
  return out
}

// What a refusal tells the user. pr_trigger_invalid comes with the server's
// own sentence on what is wrong, safe to show.
export function prTriggerErrorText(
  err: unknown,
  t: Translate<MessageKey>,
): string {
  if (!(err instanceof RequestError)) return t('jobs.prTriggers.failed')
  if (err.code === 'pr_trigger_invalid' && err.message)
    return t('jobs.prTriggers.form.invalid', {
      reason: visibleUnsafe(err.message),
    })
  return serverErrorText(err, t)
}

// A whole number from 1 to most, or none
function count(text: string, most: number): number | undefined {
  const n = Number(text)
  return Number.isInteger(n) && n >= 1 && n <= most ? n : undefined
}

// Adds a pull request trigger or changes one: its title, the workspace of
// the repository whose pull requests it reads, the authors it takes (GitHub
// logins, kept by their numeric ids), drafts, further rounds when new
// commits come, the prompt and the agent of each review, and whether the
// agent posts its review or Termote posts the draft the user approved.
// Saving approves it, so only a browser signed in to this server saves;
// any other reads it. The agent never runs in bypass: it runs the author's
// code.
export function PRTriggerEditSheet({
  trigger: opened,
  groups,
  named,
  canGrant,
  readOnly,
  onClose,
}: Props) {
  const { t } = useT()
  const ids = useId()
  const titleRef = useRef<HTMLInputElement>(null)
  // The trigger as the save changes it: the one opened, or the one read
  // again after it changed meanwhile, once the user chose to save over it
  const [trigger, setTrigger] = useState(opened)
  // It changed since it was read: the draft stays, this is what it is now
  const [changed, setChanged] = useState<PRTrigger | null>(null)
  const run = opened?.run
  const startKind = run && isKind(run.kind) ? run.kind : 'claude'
  const [title, setTitle] = useState(opened?.title ?? '')
  const [workspace, setWorkspace] = useState(opened?.workspace ?? '')
  const [authors, setAuthors] = useState(
    opened?.authors.map((a) => a.login).join(', ') ?? '',
  )
  const [drafts, setDrafts] = useState(opened?.drafts ?? false)
  const [rereview, setRereview] = useState(opened?.rereview ?? true)
  const [quiet, setQuiet] = useState(
    String(opened?.quietMinutes || DEFAULT_QUIET),
  )
  const [rounds, setRounds] = useState(
    String(opened?.maxRounds || DEFAULT_ROUNDS),
  )
  const [prompt, setPrompt] = useState(opened?.prompt ?? DEFAULT_PR_PROMPT)
  const [kind, setKind] = useState<StartAgentKind>(startKind)
  const [mode, setMode] = useState(reviewModeOf(startKind, run?.mode))
  const [post, setPost] = useState<'draft' | 'post'>(
    run?.postReview === 'post' ? 'post' : 'draft',
  )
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
  // A trigger whose repository is open nowhere now keeps it with no
  // workspace picked; a new one reads the workspace picked
  const keepsRepo =
    !!trigger &&
    !(trigger.workspace && named.some((g) => g.id === trigger.workspace))

  const modes = reviewModes(kind)
  const modeInfo = agentModeInfo(kind, mode)
  const lines = prompt.split('\n')
  const bang = lines.filter((l) => l.trimStart().startsWith('!')).length

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!canSave || saving) return
    if (!pickedWorkspace && !keepsRepo) {
      setProblem(t('jobs.prTriggers.form.noRepo'))
      return
    }
    const logins = parseLogins(authors)
    if (logins.length === 0 || logins.length > MAX_AUTHORS) {
      setProblem(t('jobs.prTriggers.form.authorsInvalid'))
      return
    }
    // With rereview off both fields are disabled: one left invalid there
    // takes its default rather than blocking the save.
    const quietN =
      count(quiet, MAX_QUIET) ?? (rereview ? undefined : DEFAULT_QUIET)
    const roundsN =
      count(rounds, MAX_ROUNDS) ?? (rereview ? undefined : DEFAULT_ROUNDS)
    if (quietN === undefined || roundsN === undefined) {
      setProblem(t('jobs.prTriggers.form.roundsInvalid'))
      return
    }
    const input: PRTriggerInput = {
      title: title.trim(),
      workspace: pickedWorkspace,
      authors: logins,
      drafts,
      rereview,
      quietMinutes: quietN,
      maxRounds: roundsN,
      prompt,
      run: {
        kind,
        ...(modeInfo.mode !== 'default' && { mode: modeInfo.mode }),
        postReview: post,
      },
      ...(trigger && { enabled: trigger.enabled }),
    }
    setSaving(true)
    setProblem(null)
    setChanged(null)
    try {
      await savePRTrigger(input, trigger ?? undefined)
      if (shown.current) onClose()
    } catch (err) {
      if (!shown.current) return
      const now =
        trigger &&
        err instanceof RequestError &&
        err.code === 'pr_trigger_changed'
          ? prTriggerById(trigger.id)
          : undefined
      if (now && now.updated !== trigger?.updated) setChanged(now)
      else setProblem(prTriggerErrorText(err, t))
      setSaving(false)
    }
  }

  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={
        trigger
          ? t('jobs.prTriggers.form.editTitle', {
              title: visibleUnsafe(trigger.title),
            })
          : t('jobs.prTriggers.form.newTitle')
      }
      focusOnOpen={() => titleRef.current?.focus()}
    >
      <form
        onSubmit={submit}
        className="flex flex-col gap-2 overflow-y-auto p-4"
        noValidate
      >
        <label htmlFor={`${ids}-title`} className={LABEL}>
          {t('jobs.prTriggers.form.titleLabel')}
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
          {t('jobs.prTriggers.form.workspaceLabel')}
        </label>
        <select
          id={`${ids}-workspace`}
          value={pickedWorkspace}
          aria-describedby={`${ids}-workspace-hint`}
          onChange={(e) => setWorkspace(e.target.value)}
          className={LINE}
        >
          <option value="">
            {trigger && keepsRepo
              ? t('jobs.prTriggers.form.workspaceKeep', {
                  repo: visibleUnsafe(trigger.repoLabel),
                })
              : t('jobs.prTriggers.form.workspacePick')}
          </option>
          {options.map((id) => (
            <option key={id} value={id}>
              {workspaceName(id, named)}
            </option>
          ))}
        </select>
        <p id={`${ids}-workspace-hint`} className={HINT}>
          {t('jobs.prTriggers.form.workspaceHint')}
        </p>
        <label htmlFor={`${ids}-authors`} className={LABEL}>
          {t('jobs.prTriggers.form.authorsLabel')}
        </label>
        <input
          id={`${ids}-authors`}
          type="text"
          value={authors}
          autoComplete="off"
          spellCheck={false}
          placeholder={LOGINS_EXAMPLE}
          aria-describedby={`${ids}-authors-hint`}
          onChange={(e) => setAuthors(e.target.value)}
          className={`${LINE} font-term`}
        />
        <p id={`${ids}-authors-hint`} className={HINT}>
          {t('jobs.prTriggers.form.authorsHint')}
        </p>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={drafts}
            onChange={(e) => setDrafts(e.target.checked)}
          />
          {t('jobs.prTriggers.form.drafts')}
        </label>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={rereview}
            onChange={(e) => setRereview(e.target.checked)}
          />
          {t('jobs.prTriggers.form.rereview')}
        </label>
        <div className="grid grid-cols-2 gap-2">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-quiet`} className={LABEL}>
              {t('jobs.prTriggers.form.quietLabel')}
            </label>
            <input
              id={`${ids}-quiet`}
              type="number"
              inputMode="numeric"
              min={1}
              max={MAX_QUIET}
              step={1}
              value={quiet}
              disabled={!rereview}
              aria-describedby={`${ids}-rounds-hint`}
              onChange={(e) => setQuiet(e.target.value)}
              className={LINE}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={`${ids}-rounds`} className={LABEL}>
              {t('jobs.prTriggers.form.roundsLabel')}
            </label>
            <input
              id={`${ids}-rounds`}
              type="number"
              inputMode="numeric"
              min={1}
              max={MAX_ROUNDS}
              step={1}
              value={rounds}
              disabled={!rereview}
              aria-describedby={`${ids}-rounds-hint`}
              onChange={(e) => setRounds(e.target.value)}
              className={LINE}
            />
          </div>
        </div>
        <p id={`${ids}-rounds-hint`} className={HINT}>
          {t('jobs.prTriggers.form.roundsHint')}
        </p>
        <label htmlFor={`${ids}-prompt`} className={LABEL}>
          {t('jobs.prTriggers.form.promptLabel')}
        </label>
        <textarea
          id={`${ids}-prompt`}
          value={prompt}
          aria-describedby={`${ids}-prompt-hint`}
          onChange={(e) => setPrompt(e.target.value)}
          className={AREA}
        />
        <p id={`${ids}-prompt-hint`} className={HINT}>
          {t('jobs.prTriggers.form.promptHint')}
        </p>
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
              {t('jobs.prTriggers.form.kindLabel')}
            </label>
            <select
              id={`${ids}-kind`}
              value={kind}
              onChange={(e) => {
                const k = e.target.value as StartAgentKind
                setKind(k)
                setMode(reviewModeOf(k, mode))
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
              {t('jobs.prTriggers.form.modeLabel')}
            </label>
            <select
              id={`${ids}-mode`}
              value={modeInfo.mode}
              onChange={(e) => setMode(e.target.value)}
              className={LINE}
            >
              {modes.map((m) => (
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
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend className={`${LABEL} mb-1 p-0`}>
            {t('jobs.prTriggers.form.postLabel')}
          </legend>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="radio"
              name={`${ids}-post`}
              value="draft"
              checked={post === 'draft'}
              onChange={() => setPost('draft')}
              className="mt-1"
            />
            {t('jobs.prTriggers.form.postDraft')}
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="radio"
              name={`${ids}-post`}
              value="post"
              checked={post === 'post'}
              onChange={() => setPost('post')}
              className="mt-1"
            />
            {t('jobs.prTriggers.form.postAgent')}
          </label>
        </fieldset>
        <div
          data-testid="pr-trigger-risk"
          className="flex items-start gap-1.5 rounded-control border border-warning/40 bg-warning/5 px-2.5 py-2 text-[12px] text-fg"
        >
          <ShieldAlert
            size={14}
            aria-hidden="true"
            className="mt-px shrink-0 text-warning"
          />
          <div className="flex flex-col gap-1">
            <p className="m-0">{t('jobs.prTriggers.form.risk')}</p>
            <p className="m-0">
              {post === 'post'
                ? t('jobs.prTriggers.form.riskPost')
                : t('jobs.prTriggers.form.riskDraft')}
            </p>
          </div>
        </div>
        <p className={HINT}>
          {canSave
            ? t('jobs.prTriggers.form.approves')
            : readOnly
              ? t('jobs.prTriggers.readOnly')
              : t('jobs.prTriggers.userOnly')}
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
            <p className="m-0">{t('jobs.prTriggers.form.changed')}</p>
            <p className="m-0 break-all font-term text-[11px] text-fg-muted">
              {visibleUnsafe(changed.title)}
              {' · '}
              {changed.authors
                .map((a) => `@${visibleUnsafe(a.login)}`)
                .join(', ')}
              {' · '}
              {t(
                changed.enabled
                  ? 'jobs.prTriggers.form.changedOn'
                  : 'jobs.prTriggers.form.changedOff',
              )}
            </p>
            <p className="m-0 line-clamp-3 whitespace-pre-wrap break-words text-fg-muted">
              {visibleUnsafe(changed.prompt)}
            </p>
            <div className="flex">
              <Button
                size="sm"
                onClick={() => {
                  setTrigger(changed)
                  setChanged(null)
                }}
              >
                {t('jobs.prTriggers.form.changedReplace')}
              </Button>
            </div>
          </div>
        )}
        <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          {canSave && (
            <Button type="submit" variant="primary" disabled={saving}>
              {t('jobs.prTriggers.form.save')}
            </Button>
          )}
        </div>
      </form>
    </Sheet>
  )
}
