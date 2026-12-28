import { ShieldAlert } from 'lucide-react'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { useOpenMachine } from '../contexts/open-machine-context'
import {
  fetchPRTriggerDefaultBase,
  type PRTrigger,
  type PRTriggerAuthor,
  type PRTriggerInput,
  type PRTriggerProposal,
  type PRTriggerRun,
  RequestError,
  type ScheduleList,
  type StartAgentKind,
} from '../hooks/use-mux-api'
import { usePRTriggerAccounts } from '../hooks/use-pr-trigger-accounts'
import { prTriggerById, savePRTrigger } from '../hooks/use-pr-triggers'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { SessionGroup } from '../types/session'
import { AGENT_MODES, agentModeOf } from '../utils/agent-modes'
import { workspaceName } from '../utils/jobs'
import { prTriggerErrorText } from '../utils/pr-trigger-error'
import {
  fillPRPrompt,
  PR_VARS,
  type PRVar,
  prJobBranch,
  prPromptValid,
  samplePRValues,
} from '../utils/pr-trigger-prompt'
import { newEntryId, UnansweredSave } from '../utils/settled-save'
import { markHidden, visibleUnsafe } from '../utils/unsafe-chars'
import { PRTriggerMatches } from './pr-trigger-matches'
import { isRunKind, RunConfigFields } from './run-config-fields'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

interface Props {
  // The trigger to change; none: a new one
  trigger: PRTrigger | null
  // The switch of a trigger not approved as it is was turned: the save turns
  // it on or off too
  enable?: boolean
  // An agent's proposal to look at, edit and save as a new trigger
  proposal?: PRTriggerProposal
  // The server reads accounts and matching pull requests for the form: an
  // older one does not
  looks?: boolean
  // The workspaces a trigger can be given: the open ones not hidden here
  groups: readonly SessionGroup[]
  // Every workspace, hidden ones under a common name: the one a trigger
  // holds is named from these
  named: readonly SessionGroup[]
  // This browser may save (signed in to the server the page came from) and the server may
  // change the triggers (not saved by a newer Termote)
  canGrant: boolean
  readOnly: boolean
  // Termote's preamble for the trigger's jobs (shown read only)
  preamble?: ScheduleList['preamble']
  // Each open workspace's main checkout, where a run without a worktree works
  checkouts?: ScheduleList['checkouts']
  onClose: () => void
}

// What each variable of the prompt is, in the form's help
const VAR_HELP: Record<PRVar, MessageKey> = {
  pr: 'jobs.prTriggers.form.var.pr',
  head: 'jobs.prTriggers.form.var.head',
  head7: 'jobs.prTriggers.form.var.head7',
  repo: 'jobs.prTriggers.form.var.repo',
  base: 'jobs.prTriggers.form.var.base',
  author: 'jobs.prTriggers.form.var.author',
  round: 'jobs.prTriggers.form.var.round',
  url: 'jobs.prTriggers.form.var.url',
}

// A trigger's modes: never bypass, nor OpenCode's auto, which approves
// whatever its config does not deny: the agent reads other people's text
const reviewModes = (kind: StartAgentKind) =>
  AGENT_MODES[kind].filter(
    (m) => m.mode !== 'bypass' && !(kind === 'opencode' && m.mode === 'auto'),
  )

// mode when kind has it as a trigger's mode, else default
const reviewModeOf = (kind: StartAgentKind, mode: string | undefined) => {
  const m = agentModeOf(kind, mode)
  return reviewModes(kind).some((r) => r.mode === m) ? m : 'default'
}

// The server's own bounds (prQuietDefault, prQuietMost, prRoundsDefault,
// prRoundsMost, maxPRAuthors, maxPRReviewers)
const DEFAULT_QUIET = 10
const MAX_QUIET = 24 * 60
const DEFAULT_ROUNDS = 5
const MAX_ROUNDS = 20
const MAX_AUTHORS = 50
const MAX_REVIEWERS = 50

// A new trigger's prompt: the server fills in its variables for each job
export const DEFAULT_PR_PROMPT =
  // i18n-ignore: what the agent is told, which the user edits
  'Review pull request {url} at commit {head7}, into {base}: correctness, tests, security and readability. Name the file and line of each finding.'

// GitHub logins as an example, the same in every language
const LOGINS_EXAMPLE = 'octocat, hubot'

const FIELD =
  'w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60'
const LINE = `${FIELD} h-9 pointer-coarse:h-touch`
const AREA = `${FIELD} min-h-24 py-2 font-term text-[13px]`
const LABEL = 'text-sm text-fg-muted'
const HINT = 'm-0 text-[12px] text-fg-muted'
const RISK =
  'flex items-start gap-1.5 rounded-control border border-warning/40 bg-warning/5 px-2.5 py-2 text-[12px] text-fg'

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

// A whole number from 1 to most, or none
function count(text: string, most: number): number | undefined {
  const n = Number(text)
  return Number.isInteger(n) && n >= 1 && n <= most ? n : undefined
}

const names = (list: readonly PRTriggerAuthor[]) =>
  list.map((a) => `@${visibleUnsafe(a.login)}`).join(', ')

// Adds a pull request trigger or changes one: its title, the workspace of
// the repository whose pull requests it reads, the authors it takes (GitHub
// logins, kept by their numeric ids), the reviewers one of whom has to be
// asked (none: whoever is), the base branch they go into, drafts,
// further rounds when new commits come, and the job each one makes, as a
// schedule's: the prompt with its variables, the agent, its mode, the
// worktree and its setup. Saving approves it, so only a browser signed in to
// the server the page came from saves, on a machine too; any other reads it. The agent never runs in bypass:
// it reads other people's text. A proposal fills in the form; its logins are
// an agent's, so it is saved only once the user was shown the account each
// one names, and as those accounts; so is any trigger that names reviewers.
export function PRTriggerEditSheet({
  trigger: opened,
  enable,
  proposal,
  looks,
  groups,
  named,
  canGrant,
  readOnly,
  preamble,
  checkouts,
  onClose,
}: Props) {
  const { t } = useT()
  const ids = useId()
  const titleRef = useRef<HTMLInputElement>(null)
  const promptRef = useRef<HTMLTextAreaElement>(null)
  // The trigger as the save changes it: the one opened, or the one read
  // again after it changed meanwhile, once the user chose to save over it
  const [trigger, setTrigger] = useState(opened)
  // It changed since it was read: the draft stays, this is what it is now
  const [changed, setChanged] = useState<PRTrigger | null>(null)
  const from = opened ?? proposal
  const run = from?.run
  const startKind = run && isRunKind(run.kind) ? run.kind : 'claude'
  const [title, setTitle] = useState(from?.title ?? '')
  const [workspace, setWorkspace] = useState(from?.workspace ?? '')
  const [authors, setAuthors] = useState(
    (opened?.authors.map((a) => a.login) ?? proposal?.authors ?? []).join(', '),
  )
  const [reviewersText, setReviewersText] = useState(
    (opened?.reviewers.map((r) => r.login) ?? proposal?.reviewers ?? []).join(
      ', ',
    ),
  )
  const [drafts, setDrafts] = useState(from?.drafts ?? false)
  const [rereview, setRereview] = useState(from?.rereview ?? true)
  const [quiet, setQuiet] = useState(
    String(from?.quietMinutes || DEFAULT_QUIET),
  )
  const [rounds, setRounds] = useState(
    String(from?.maxRounds || DEFAULT_ROUNDS),
  )
  const [prompt, setPrompt] = useState(from?.prompt ?? DEFAULT_PR_PROMPT)
  const [kind, setKind] = useState<StartAgentKind>(startKind)
  const [mode, setMode] = useState(reviewModeOf(startKind, run?.mode))
  const [base, setBase] = useState(from?.base ?? '')
  // The user typed a base: the default branch read never replaces it
  const [baseTyped, setBaseTyped] = useState(!!from)
  const [branch, setBranch] = useState(run?.branch ?? '')
  // Off unless asked for: the setup may copy secrets where the agent reads
  // other people's text
  const [setup, setSetup] = useState(run?.setup === 'full')
  const machine = useOpenMachine()
  // A new one's id (a proposal's own), the same for every try, and whether
  // one of them got no answer: it may be saved already
  const [newId] = useState(() => proposal?.id ?? newEntryId())
  // The proposal was dismissed or expired meanwhile: the draft stays, and is
  // saved without it once the user asks again, under the same id: another
  // tab's save of it may still land, and is then found
  const [gone, setGone] = useState(false)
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

  // A new trigger's base: the default branch of the workspace's GitHub
  // repository, read once one is picked, unless the user typed one
  useEffect(() => {
    if (baseTyped || !pickedWorkspace) return
    // The last workspace's default never stays for this one: a failed
    // read leaves the base empty to type
    setBase('')
    let live = true
    fetchPRTriggerDefaultBase(pickedWorkspace).then(
      (b) => {
        if (live && b) setBase(b)
      },
      () => {},
    )
    return () => {
      live = false
    }
  }, [pickedWorkspace, baseTyped])

  // Accounts are read and the save is held to them, from the first list that
  // allows it on: a later list from an older Termote (put back meanwhile)
  // changes nothing, so it refuses the save rather than saving whoever the
  // logins name
  const [held, setHeld] = useState(!!looks)
  if (looks && !held) setHeld(true)
  const logins = parseLogins(authors)
  const reviewers = parseLogins(reviewersText)
  const loginsOK = logins.length > 0 && logins.length <= MAX_AUTHORS
  const reviewersOK = reviewers.length <= MAX_REVIEWERS
  const look = {
    workspace: pickedWorkspace,
    trigger: trigger?.id,
    logins,
    reviewers,
  }
  const known = usePRTriggerAccounts(look, opened ?? undefined)
  // Reviewers are always held to the accounts shown: the server takes them
  // no other way, and an older one is told apart as the accounts are read
  const holds = held || reviewers.length > 0
  const canLook =
    canSave &&
    holds &&
    loginsOK &&
    reviewersOK &&
    (!!pickedWorkspace || keepsRepo)
  const accounts = known.accounts
  const all = accounts && [...accounts.authors, ...accounts.reviewers]
  const found = !!accounts?.authors.length && !!all?.every((a) => a.id > 0)
  // An agent wrote these logins, or some are reviewers: the user sees whose
  // they are first
  const unseen = (!!proposal || reviewers.length > 0) && !found
  const checkAccounts = () => {
    if (canLook && !known.accounts && !known.reading) known.check()
  }
  // A proposal's accounts are read as it opens, and again on another
  // repository, as those of a trigger with reviewers are; the logins typed
  // since, when the field is left
  const checkRef = useRef(checkAccounts)
  checkRef.current = checkAccounts
  // biome-ignore lint/correctness/useExhaustiveDependencies: read again when the workspace changes, or an earlier try's trigger is what is changed
  useEffect(() => {
    if (proposal || reviewers.length > 0) checkRef.current()
  }, [proposal, pickedWorkspace, trigger?.id])

  const lines = prompt.split('\n')
  const bang = lines.filter((l) => l.trimStart().startsWith('!')).length
  // The field shows none of these, yet saving approves them too
  const hidden = lines.map(markHidden).filter((l) => l.count > 0)
  const promptOK = prPromptValid(prompt)
  const b = branch.trim()

  // Puts {name} where the cursor is in the prompt
  const insertVar = (name: PRVar) => {
    // Rendered with the form: the button is in it too
    const area = promptRef.current as HTMLTextAreaElement
    const token = `{${name}}`
    const at = area.selectionStart
    setPrompt(prompt.slice(0, at) + token + prompt.slice(area.selectionEnd))
    requestAnimationFrame(() => {
      area.focus()
      area.setSelectionRange(at + token.length, at + token.length)
    })
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!canSave || saving || !promptOK || unseen) return
    if (!pickedWorkspace && !keepsRepo) {
      setProblem(t('jobs.prTriggers.form.noRepo'))
      return
    }
    if (!loginsOK) {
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
    if (!base.trim()) {
      setProblem(t('jobs.prTriggers.form.baseMissing'))
      return
    }
    const r: PRTriggerRun = {
      kind,
      ...(mode !== 'default' && { mode }),
      ...(b && { branch: b, base: base.trim() }),
      setup: b && setup ? 'full' : 'none',
    }
    const input: PRTriggerInput = {
      title: title.trim(),
      workspace: pickedWorkspace,
      authors: logins,
      reviewers,
      base: base.trim(),
      drafts,
      rereview,
      quietMinutes: quietN,
      maxRounds: roundsN,
      prompt,
      run: r,
      ...(trigger && { enabled: enable ?? trigger.enabled }),
      ...(holds &&
        found && {
          accounts: all?.map(({ login, id, host }) => ({ login, id, host })),
        }),
    }
    setSaving(true)
    setProblem(null)
    setChanged(null)
    try {
      await savePRTrigger(
        input,
        trigger ?? {
          id: newId,
          again: again.current,
          ...(proposal && !gone && { proposal: true }),
        },
      )
      if (shown.current) onClose()
    } catch (err) {
      if (!shown.current) return
      if (err instanceof UnansweredSave) again.current = true
      // A login names another account now: shown before the next try
      if (err instanceof RequestError && err.code === 'pr_author_changed')
        known.check()
      if (err instanceof RequestError && err.code === 'proposal_gone') {
        setGone(true)
        again.current = true
        setProblem(t('jobs.prTriggers.form.proposalGone'))
        setSaving(false)
        return
      }
      const now =
        err instanceof RequestError && err.code === 'pr_trigger_changed'
          ? prTriggerById(trigger?.id ?? newId)
          : undefined
      if (now && !trigger) {
        // An earlier try was saved, with another draft: this one changes it
        setTrigger(now)
        setProblem(t('jobs.save.savedBefore'))
      } else if (now && now.updated !== trigger?.updated) setChanged(now)
      else setProblem(prTriggerErrorText(err, t))
      setSaving(false)
    }
  }

  const accountList = (label: MessageKey, list: PRTriggerAuthor[]) => (
    <ul
      aria-label={t(label)}
      className="m-0 flex max-h-32 list-none flex-col gap-0.5 overflow-y-auto p-0"
    >
      {list.map((a) => (
        <li
          key={a.login.toLowerCase()}
          className={a.id > 0 ? undefined : 'text-danger'}
        >
          {a.id > 0
            ? t('jobs.prTriggers.form.account', {
                login: visibleUnsafe(a.login),
                id: String(a.id),
              })
            : t('jobs.prTriggers.form.accountNone', {
                login: visibleUnsafe(a.login),
              })}
          {a.bot && ` · ${t('jobs.prTriggers.form.accountBot')}`}
        </li>
      ))}
    </ul>
  )

  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={
        trigger
          ? t('jobs.prTriggers.form.editTitle', {
              title: visibleUnsafe(trigger.title),
            })
          : t(
              proposal
                ? 'jobs.prTriggers.form.proposalTitle'
                : 'jobs.prTriggers.form.newTitle',
            )
      }
      focusOnOpen={() => titleRef.current?.focus()}
    >
      <form
        onSubmit={submit}
        className="flex flex-col gap-2 overflow-y-auto p-4"
        noValidate
      >
        {enable !== undefined && (
          <p role="status" className="m-0 text-[12px] text-warning">
            {t(
              enable
                ? 'jobs.prTriggers.form.turnOn'
                : 'jobs.prTriggers.form.turnOff',
            )}
          </p>
        )}
        {machine.label && (
          <p className={HINT}>
            {t('jobs.prTriggers.form.onMachine', {
              machine: visibleUnsafe(machine.label),
            })}
          </p>
        )}
        {proposal && (
          <p className={HINT}>
            {t('jobs.prTriggers.form.proposalHint', {
              repo: visibleUnsafe(proposal.repoLabel),
            })}
          </p>
        )}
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
          onBlur={checkAccounts}
          className={`${LINE} font-term`}
        />
        <p id={`${ids}-authors-hint`} className={HINT}>
          {t('jobs.prTriggers.form.authorsHint')}
        </p>
        <label htmlFor={`${ids}-reviewers`} className={LABEL}>
          {t('jobs.prTriggers.form.reviewersLabel')}
        </label>
        <input
          id={`${ids}-reviewers`}
          type="text"
          value={reviewersText}
          autoComplete="off"
          spellCheck={false}
          aria-describedby={`${ids}-reviewers-hint`}
          aria-invalid={!reviewersOK}
          onChange={(e) => setReviewersText(e.target.value)}
          onBlur={checkAccounts}
          className={`${LINE} font-term`}
        />
        <p id={`${ids}-reviewers-hint`} className={HINT}>
          {t('jobs.prTriggers.form.reviewersHint')}
        </p>
        {!reviewersOK && (
          <p role="alert" className="m-0 text-[12px] text-danger">
            {t('jobs.prTriggers.form.reviewersInvalid')}
          </p>
        )}
        {canSave && holds && (
          <div className="flex flex-col gap-1 text-[12px] text-fg-muted">
            {accounts &&
              accountList('jobs.prTriggers.form.accounts', accounts.authors)}
            {!!accounts?.reviewers.length && (
              <>
                <span aria-hidden="true">
                  {t('jobs.prTriggers.form.reviewerAccounts')}
                </span>
                {accountList(
                  'jobs.prTriggers.form.reviewerAccounts',
                  accounts.reviewers,
                )}
              </>
            )}
            {known.reading && (
              <p role="status" className="m-0">
                {t('jobs.prTriggers.form.accountsReading')}
              </p>
            )}
            {!!known.error && (
              <p role="alert" className="m-0 text-danger">
                {prTriggerErrorText(known.error, t)}
              </p>
            )}
            {unseen && !known.reading && (
              <p className="m-0">
                {t(
                  proposal
                    ? 'jobs.prTriggers.form.accountsFirst'
                    : 'jobs.prTriggers.form.reviewersFirst',
                )}
              </p>
            )}
            {!accounts && (
              <div className="flex">
                <Button
                  size="sm"
                  disabled={!canLook || known.reading}
                  onClick={known.check}
                >
                  {t('jobs.prTriggers.form.accountsCheck')}
                </Button>
              </div>
            )}
          </div>
        )}
        <label htmlFor={`${ids}-base`} className={LABEL}>
          {t('jobs.prTriggers.form.baseLabel')}
        </label>
        <input
          id={`${ids}-base`}
          type="text"
          value={base}
          autoComplete="off"
          spellCheck={false}
          aria-describedby={`${ids}-base-hint`}
          onChange={(e) => {
            setBase(e.target.value)
            setBaseTyped(true)
          }}
          className={`${LINE} font-term`}
        />
        <p id={`${ids}-base-hint`} className={HINT}>
          {t('jobs.prTriggers.form.baseHint')}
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
        {canLook && (
          <PRTriggerMatches
            condition={{ ...look, base: base.trim(), drafts }}
          />
        )}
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
          ref={promptRef}
          id={`${ids}-prompt`}
          value={prompt}
          aria-describedby={`${ids}-prompt-hint`}
          aria-invalid={!promptOK}
          onChange={(e) => setPrompt(e.target.value)}
          className={AREA}
        />
        <p id={`${ids}-prompt-hint`} className={HINT}>
          {t('jobs.prTriggers.form.promptHint')}
        </p>
        <ul
          aria-label={t('jobs.prTriggers.form.vars')}
          className="m-0 flex list-none flex-col gap-1 p-0 text-[12px] text-fg-muted"
        >
          {PR_VARS.map((name) => (
            <li key={name} className="flex items-center gap-2">
              <Button
                size="sm"
                onClick={() => insertVar(name)}
                aria-label={t('jobs.prTriggers.form.insertVar', {
                  name: `{${name}}`,
                })}
              >
                <span className="font-term">{`{${name}}`}</span>
              </Button>
              <span>{t(VAR_HELP[name])}</span>
            </li>
          ))}
        </ul>
        {promptOK ? (
          <section
            aria-label={t('jobs.prTriggers.form.preview')}
            className="flex flex-col gap-1 rounded-control border border-border px-3 py-2 text-[12px]"
          >
            <h4 className="m-0 text-[12px] font-semibold text-fg-muted">
              {t('jobs.prTriggers.form.preview')}
            </h4>
            <pre className="m-0 max-h-32 overflow-y-auto whitespace-pre-wrap break-words font-term text-[11px]">
              {fillPRPrompt(prompt, samplePRValues(base.trim()))
                .split('\n')
                .map((l) => `${visibleUnsafe(l)}\n`)
                .join('')}
            </pre>
          </section>
        ) : (
          <p role="alert" className="m-0 text-[12px] text-danger">
            {t('errors.pr_trigger_placeholder')}
          </p>
        )}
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
            setMode(reviewModeOf(k, mode))
          }}
          mode={mode}
          onMode={setMode}
          modes={reviewModes}
          branch={branch}
          onBranch={setBranch}
          branchHint={
            b
              ? t('jobs.prTriggers.form.branchHint', {
                  example: visibleUnsafe(prJobBranch(b, 42, 1)),
                  base: visibleUnsafe(base.trim() || 'main'),
                })
              : t('jobs.prTriggers.form.branchNone')
          }
          setup={setup}
          onSetup={setSetup}
          setupNote={
            setup && (
              <p
                role="status"
                className="m-0 flex items-start gap-1.5 text-[12px] text-warning"
              >
                <ShieldAlert
                  size={14}
                  aria-hidden="true"
                  className="mt-px shrink-0"
                />
                <span>{t('jobs.prTriggers.form.setupRisk')}</span>
              </p>
            )
          }
          folder={
            pickedWorkspace ? checkouts?.[pickedWorkspace] : trigger?.checkout
          }
          preamble={preamble}
          prompt={prompt}
        />
        <div data-testid="pr-trigger-risk" className={RISK}>
          <ShieldAlert
            size={14}
            aria-hidden="true"
            className="mt-px shrink-0 text-warning"
          />
          <ul className="m-0 flex list-disc flex-col gap-1 pl-4">
            <li>{t('jobs.prTriggers.form.riskReads')}</li>
            <li>{t('jobs.prTriggers.form.riskRuns')}</li>
            <li>{t('jobs.prTriggers.form.riskSecrets')}</li>
            <li>{t('jobs.prTriggers.form.riskAuthors')}</li>
          </ul>
        </div>
        <p className={HINT}>
          {canSave
            ? t(
                reviewers.length > 0
                  ? 'jobs.prTriggers.form.approvesReviewers'
                  : 'jobs.prTriggers.form.approves',
              )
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
              {names(changed.authors)}
              {changed.reviewers.length > 0 &&
                ` · ${t('jobs.prTriggers.reviewers', { logins: names(changed.reviewers) })}`}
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
            <Button
              type="submit"
              variant="primary"
              disabled={saving || !promptOK || unseen}
            >
              {t('jobs.prTriggers.form.save')}
            </Button>
          )}
        </div>
      </form>
    </Sheet>
  )
}
