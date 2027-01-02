import { ShieldAlert } from 'lucide-react'
import { useId, useState } from 'react'
import { agentLabel } from '../chat-agents'
import {
  useMachineSupport,
  useOpenMachine,
} from '../contexts/open-machine-context'
import { runJob, setJobAfterCheck, setJobCheck } from '../hooks/use-jobs'
import { type Job, RequestError } from '../hooks/use-mux-api'
import { LANGUAGES, type Locale } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { runModeText } from '../utils/agent-modes'
import { currentMachine } from '../utils/api-base'
import { failureText, leftCause, waitText } from '../utils/job-failure'
import { runApprovable, runOpen } from '../utils/jobs'
import { refusedByOlderMachine } from '../utils/machine-version'
import { errorKey, serverErrorText } from '../utils/server-error'
import { unanswered } from '../utils/settled-save'
import {
  markHidden,
  markHiddenLine,
  visibleUnsafe,
} from '../utils/unsafe-chars'
import { JobAutoWaits } from './job-chain'
import { MachineTooOld } from './machine-too-old'
import { PreambleNote } from './preamble-note'
import { Button } from './ui/button'
import { Switch } from './ui/switch'

// The prompt Termote sends the agent it starts: the issue's sentence first,
// a blank line, then the job's prompt; after a prompt that is a "/" command,
// which must come first (withIssueLine on the server)
export function runPromptOf(job: Job): string {
  const line = job.issueLine ?? ''
  const prompt = job.prompt ?? ''
  if (!line || prompt.startsWith(line) || prompt.endsWith(line)) return prompt
  if (!prompt) return line
  if (prompt.startsWith('/')) return `${prompt}\n\n${line}`
  return `${line}\n\n${prompt}`
}

interface Props {
  job: Job
  // This browser may approve: signed in to the server the page came from
  // (canGrant), whose word a machine takes
  canApprove: boolean
  // The job can be changed here: its check turned on or off
  canChange?: boolean
  // The server takes a run that goes on from checked jobs
  canChain?: boolean
  // Every job held: the names of those this one waits on
  jobs?: readonly Job[]
}

// A job's run: what Termote starts for it on its own and how that stands.
// The card shows what an approval covers before the button: the agent and
// its mode, the worktree or the folder, the start of the prompt with any line that would
// run as a shell command, and a warning for a mode that loosens the agent's
// permissions. Approve sends the digest the server gave for that, so a
// change made meanwhile is refused (run_changed), never approved unseen.
// A run stopped at once, no failure counted: why, in the user's words
const STOPPED: Record<string, MessageKey> = {
  dialog_closed: 'jobs.run.dialogClosed',
  worktree_left: 'jobs.run.worktreeLeft',
  tab_left: 'jobs.run.tabLeft',
  chain_base_missing: 'jobs.run.baseMissing',
  chain_branch_exists: 'jobs.run.branchExists',
  chain_base_other: 'jobs.run.baseOther',
}

// What a failed start left behind, said beside a used approval, where the
// way on is another approval and not Try again
const LEFT: Record<string, MessageKey> = {
  worktree_left: 'jobs.run.leftWorktree',
  tab_left: 'jobs.run.leftTab',
}

const NO_JOBS: readonly Job[] = []

const isBang = (l: string) => l.trimStart().startsWith('!')

// How job's run stands, the most pressing first, and its colour
export function runState(
  job: Job,
  t: Translate<MessageKey>,
  locale: Locale,
): { state: string; tone: string } {
  const { run, runView: view, dispatch } = job
  if (dispatch?.lease)
    return { state: t('jobs.run.starting'), tone: 'text-fg-muted' }
  if (view?.used) {
    const used = t(view.blocked ? errorKey(view.blocked) : 'jobs.run.used')
    const left = LEFT[dispatch?.error ?? '']
    return {
      state: left ? `${used}${LANGUAGES[locale].stop}${t(left)}` : used,
      tone: 'text-warning',
    }
  }
  if (dispatch?.failed) {
    const stop = STOPPED[dispatch.error ?? '']
    return {
      state: stop
        ? t(stop)
        : t('jobs.run.gaveUp', { count: dispatch.fails ?? 0 }),
      tone: 'text-danger',
    }
  }
  if (dispatch?.prompt)
    return { state: t('jobs.run.promptPending'), tone: 'text-fg-muted' }
  if (!runOpen(job))
    return { state: t('jobs.run.started'), tone: 'text-fg-muted' }
  if (view?.unsupported)
    return { state: t('jobs.run.unsupported'), tone: 'text-warning' }
  if (view?.waits) {
    const key = view.approved ? 'jobs.run.approvedWaits' : 'jobs.run.cannotYet'
    return {
      state: t(key, { reason: waitText(view.waits, t) }),
      tone: 'text-warning',
    }
  }
  if (view?.blocked)
    return { state: t(errorKey(view.blocked)), tone: 'text-warning' }
  if (view?.approved)
    return { state: t('jobs.run.approved'), tone: 'text-success' }
  return run?.approval || view?.changed
    ? { state: t('jobs.run.changed'), tone: 'text-warning' }
    : { state: t('jobs.run.waiting'), tone: 'text-fg-muted' }
}

// The code of the last failure still to be told: what failed before something
// was left, else the error unless runState says it already
function untoldFailure({ dispatch, runView }: Job): string | undefined {
  if (!dispatch?.error || dispatch.lease) return undefined
  const told = runView?.used ? LEFT : dispatch.failed ? STOPPED : {}
  return (
    leftCause(dispatch) ||
    (Object.hasOwn(told, dispatch.error) ? undefined : dispatch.error)
  )
}

type Run = NonNullable<Job['run']>

// The agent, its mode and the worktree of a run
export function RunSummary({ run }: { run: Run }) {
  const { t, locale } = useT()
  const kind = agentLabel(run.kind)
  const heads = (run.afterCheck && run.afterHeads) || []
  return (
    <p className="m-0">
      {t('jobs.run.summary', {
        kind: kind === 'agent' ? markHiddenLine(run.kind) : kind,
        mode: runModeText(run, t, markHiddenLine),
      })}
      {run.worktree && (
        <>
          {' · '}
          <span className="break-all font-term text-[11px]">
            {markHiddenLine(run.worktree.branch)}
          </span>
          {run.worktree.base && (
            <span className="text-fg-muted">
              {' '}
              {t('jobs.run.from', { base: markHiddenLine(run.worktree.base) })}
            </span>
          )}
          {run.setup === 'none' && (
            <span className="text-fg-muted">
              {' · '}
              {t('jobs.run.noSetup')}
            </span>
          )}
        </>
      )}
      {heads.length > 0 && (
        <span className="block text-warning">
          {t('jobs.chain.keptFrom', {
            shas: markHiddenLine(
              heads
                .map((h) => h.slice(0, 12))
                .join(LANGUAGES[locale].listComma),
            ),
          })}
        </span>
      )}
    </p>
  )
}

// Where a run without a worktree starts: an approval is for that folder. The
// one approved too, when the job would start in another now
export function RunFolder({ job }: { job: Job }) {
  const { t } = useT()
  const { folder, approvedFolder } = job.runView ?? {}
  if (job.run?.worktree || !folder) return null
  return (
    <p className="m-0 break-all">
      {t('jobs.run.folder', { path: markHiddenLine(folder) })}
      {approvedFolder && (
        <span className="block text-warning">
          {t('jobs.run.folderApproved', {
            path: markHiddenLine(approvedFolder),
          })}
        </span>
      )}
    </p>
  )
}

// The warning about a mode that loosens the agent's permissions
export function RunLoosens() {
  const { t } = useT()
  return (
    <p className="m-0 flex items-start gap-1.5 text-warning">
      <ShieldAlert size={14} aria-hidden="true" className="mt-px shrink-0" />
      <span>{t('jobs.run.loosens')}</span>
    </p>
  )
}

// What an approval of job's run allows besides Automation, while there is one
// to give or one in force
export function RunCliStart({ job }: { job: Job }) {
  const { t, locale } = useT()
  const view = job.runView
  if (!runApprovable(job) && !(runOpen(job) && view?.approved)) return null
  return (
    <p className="m-0 text-fg-muted">
      {t('jobs.run.cliStart', {
        command: `termote agents start --job ${visibleUnsafe(job.id)}`,
      })}
      {job.run?.afterCheck &&
        `${LANGUAGES[locale].sentenceGap}${t('jobs.run.cliStartAfter')}`}
      {view?.loosens && `${LANGUAGES[locale].sentenceGap}${t('jobs.run.once')}`}
    </p>
  )
}

// The start of the prompt Termote sends, and every line of it that may run
// as a shell command or has a character its reader would not see; whole where
// nothing else shows the rest
export function RunPromptStart({ job, whole }: { job: Job; whole?: boolean }) {
  const { t } = useT()
  const prompt = runPromptOf(job)
  if (!prompt) return null
  const lines = prompt.split('\n')
  const shown = whole ? lines : lines.slice(0, 6)
  const bang = lines.filter(isBang).length
  const hidden = lines.reduce((n, l) => n + markHidden(l).count, 0)
  // Those past the start shown: listed too, so none is approved unseen
  const late = lines
    .slice(shown.length)
    .filter((l) => isBang(l) || markHidden(l).count > 0)
  return (
    <div className="flex flex-col gap-1">
      <span className="text-fg-muted">
        {t(whole ? 'jobs.card.prompt' : 'jobs.run.promptStart')}
      </span>
      <pre className="m-0 max-h-32 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-2 font-term text-[11px] ui-terminal:bg-bg">
        {shown.map((l, i) => (
          <span
            // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one prompt, in order
            key={i}
            className={isBang(l) ? 'text-danger' : undefined}
          >
            {markHiddenLine(l)}
            {'\n'}
          </span>
        ))}
        {lines.length > shown.length && '…'}
      </pre>
      {bang > 0 && (
        <span className="text-danger">
          {t('jobs.run.bangLines', { count: bang })}
        </span>
      )}
      {hidden > 0 && (
        <span className="text-danger">
          {t('jobs.run.hiddenChars', { count: hidden })}
        </span>
      )}
      {late.length > 0 && (
        <pre
          data-testid="job-run-late-commands"
          className="m-0 max-h-32 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-2 font-term text-[11px] text-danger ui-terminal:bg-bg"
        >
          {late.map((l) => `${markHiddenLine(l)}\n`).join('')}
        </pre>
      )}
    </div>
  )
}

// The check commands an approval covers, and whose rights they run with
export function RunCheckCommands({ view }: { view: Job['runView'] }) {
  const { t } = useT()
  const commands = view?.checkCommands ?? []
  if (commands.length === 0) return null
  return (
    <div className="flex flex-col gap-1">
      <span className="text-fg-muted">
        {t('jobs.run.checkCommands', { minutes: view?.checkTimeout ?? 0 })}
      </span>
      <pre
        data-testid="job-run-check"
        className="m-0 max-h-40 overflow-y-auto whitespace-pre-wrap break-words rounded-control bg-surface-raised px-2.5 py-2 font-term text-[11px] ui-terminal:bg-bg"
      >
        {commands.map((l) => `${markHiddenLine(l)}\n`).join('')}
      </pre>
      <span className="text-warning">{t('jobs.run.checkWarning')}</span>
    </div>
  )
}

export function JobRunSection({
  job,
  canApprove,
  canChange,
  canChain,
  jobs = NO_JOBS,
}: Props) {
  const { t, locale } = useT()
  const checkId = useId()
  const chainId = useId()
  const [busy, setBusy] = useState(false)
  // op: what a call without an answer asked for; once the card no longer
  // offers it, that tells more than the lost answer
  const [problem, setProblem] = useState<{
    text: string
    op?: 'approve' | 'retry'
  } | null>(null)
  const machine = useOpenMachine()
  // The machine open here answered as an older Termote does
  const [refused, setRefused] = useState(false)
  const reported = useMachineSupport('bridgeRuns')
  const support = refused ? 'old' : reported
  const run = job.run
  if (!run) return null
  const view = job.runView
  const dispatch = job.dispatch
  const open = job.state === 'todo' && !job.agent
  const commands = view?.checkCommands ?? []
  const act = async (op: 'approve' | 'retry' | 'check' | 'chain') => {
    setBusy(true)
    setProblem(null)
    try {
      if (op === 'check') await setJobCheck(job, run, !run.check)
      else if (op === 'chain')
        await setJobAfterCheck(job, run, !!run.check, !run.afterCheck)
      else await runJob(job, op)
    } catch (err) {
      if (refusedByOlderMachine(err)) setRefused(true)
      else
        setProblem({
          text:
            err instanceof RequestError
              ? serverErrorText(err, t)
              : t('jobs.run.failed'),
          op:
            unanswered(err) && (op === 'approve' || op === 'retry')
              ? op
              : undefined,
        })
    } finally {
      setBusy(false)
    }
  }
  const { state, tone } = runState(job, t, locale)
  const failure = untoldFailure(job)
  const canApproveNow = runApprovable(job)
  if (
    problem?.op &&
    !(problem.op === 'approve' ? canApproveNow : dispatch?.failed)
  )
    setProblem(null)
  // A used approval is given again, not its start tried again
  const canRetry = !!dispatch?.failed && !view?.used
  // What the buttons below would do now
  const offers = canApproveNow || canRetry
  const onMachine = currentMachine() !== ''
  return (
    <section
      aria-label={t('jobs.run.title')}
      className="flex flex-col gap-2 rounded-control border border-border px-3 py-2.5 text-[12px]"
    >
      <h4 className="m-0 text-[12px] font-semibold text-fg-muted">
        {t('jobs.run.title')}
      </h4>
      <RunSummary run={run} />
      <RunFolder job={job} />
      <p role="status" className={`m-0 ${tone}`}>
        {state}
      </p>
      {open && <JobAutoWaits job={job} jobs={jobs} />}
      {failure && (
        <p className="m-0 text-fg-muted">
          {t('jobs.run.lastError', { reason: failureText(failure, t) })}
        </p>
      )}
      {view?.loosens && <RunLoosens />}
      <RunCliStart job={job} />
      {view?.noResume && !view.unsupported && (
        <p className="m-0 text-fg-muted">{t('jobs.run.noResume')}</p>
      )}
      {open && <RunPromptStart job={job} />}
      {open &&
        canChange &&
        !dispatch?.lease &&
        run.worktree &&
        (run.check || commands.length > 0) && (
          <div className="flex items-center gap-3">
            <span id={checkId} className="min-w-0 flex-1">
              {t('jobs.run.checkSwitch')}
            </span>
            <Switch
              checked={!!run.check}
              disabled={busy}
              labelledBy={checkId}
              onChange={() => void act('check')}
            />
          </div>
        )}
      {open &&
        canChange &&
        !dispatch?.lease &&
        canChain &&
        run.worktree &&
        (run.afterCheck || !!job.after?.length) && (
          <div className="flex items-center gap-3">
            <span className="flex min-w-0 flex-1 flex-col">
              <span id={chainId}>{t('jobs.chain.switch')}</span>
              <span className="text-fg-muted">
                {t('jobs.chain.switchHint')}
              </span>
            </span>
            <Switch
              checked={!!run.afterCheck}
              disabled={busy}
              labelledBy={chainId}
              onChange={() => void act('chain')}
            />
          </div>
        )}
      {open && run.check && <RunCheckCommands view={view} />}
      {view?.preamble && (
        <PreambleNote
          text={view.preamble}
          v={view.preambleV ?? 0}
          via={view.preambleVia}
        />
      )}
      {onMachine && offers && support === 'ready' && (
        <p className="m-0 text-fg-muted">
          {t(canApprove ? 'jobs.run.onMachine' : 'jobs.run.signIn', {
            machine: visibleUnsafe(machine.label),
          })}
        </p>
      )}
      {offers && support === 'old' && <MachineTooOld />}
      {canApprove && support === 'ready' && (
        <div className="flex flex-wrap items-center gap-2">
          {canApproveNow && (
            <Button
              size="sm"
              variant="primary"
              disabled={busy}
              onClick={() => void act('approve')}
            >
              {t('jobs.run.approve')}
            </Button>
          )}
          {canRetry && (
            <Button size="sm" disabled={busy} onClick={() => void act('retry')}>
              {t('jobs.run.retry')}
            </Button>
          )}
        </div>
      )}
      {problem && (
        <p role="alert" className="m-0 text-danger">
          {problem.text}
        </p>
      )}
    </section>
  )
}
