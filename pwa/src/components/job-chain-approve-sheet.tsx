import { useId, useState } from 'react'
import { useOpenMachine } from '../contexts/open-machine-context'
import { approveRuns, reloadJobs, setChainAfterCheck } from '../hooks/use-jobs'
import {
  type Job,
  type JobRefusal,
  RequestError,
  RUNS_APPROVE_MOST,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import { currentMachine } from '../utils/api-base'
import {
  chainOf,
  jobNames,
  jobWorkspace,
  runApproveBlock,
  runOpen,
  workspaceName,
} from '../utils/jobs'
import { errorKey, serverErrorText } from '../utils/server-error'
import { markHiddenLine, visibleUnsafe } from '../utils/unsafe-chars'
import { JOB_STATE_WORDS } from './job-card'
import {
  RunCheckCommands,
  RunCliStart,
  RunFolder,
  RunLoosens,
  RunPromptStart,
  RunSummary,
  runPromptOf,
  runState,
} from './job-run-section'
import { PreambleNote } from './preamble-note'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'
import { Switch } from './ui/switch'
import { WorktreeSetupSheet } from './worktree-setup-sheet'

const NO_IDS: ReadonlySet<string> = new Set()

// What the user reads of the jobs to approve, told apart from what the sheet's
// own switch sets: another job, prompt, worktree... than the one read has to be
// read again before it is approved
function readOf(todo: readonly Job[]): { core: string; checks: string } {
  return {
    core: JSON.stringify(
      todo.map((j) => {
        const { kind, mode, worktree, setup, afterHeads } = j.run ?? {}
        const run = [kind, mode, worktree, setup, afterHeads]
        const place = [j.workspace, j.repo, j.runView?.folder]
        return [j.id, j.title, runPromptOf(j), j.after, place, run]
      }),
    ),
    checks: JSON.stringify(
      todo.map((j) => [
        j.run?.afterCheck,
        j.run?.check && (j.runView?.checkSum ?? ''),
      ]),
    ),
  }
}

interface Props {
  // Any job of the chain
  jobId: string
  jobs: readonly Job[]
  // The groups, for the workspaces' names
  groups?: readonly { id: string; name: string }[]
  onClose: () => void
}

// The approval of a whole chain: every unfinished job joined by what it
// waits on, in the order they run, each with all that its own card shows
// before an approval, then one button for those not approved yet. The server
// approves all of them or none, each as it is shown here. One switch has them
// go on from one another once checked: it is saved first and the jobs read
// again, so what is approved is always what the server holds. Any other change
// while the sheet is open (a job an agent adds to the chain) is not approved
// before the user says they read it.
export function JobChainApproveSheet({ jobId, jobs, groups, onClose }: Props) {
  const { t, locale } = useT()
  const [openParen, closeParen] = LANGUAGES[locale].parens
  const switchId = useId()
  const machine = useOpenMachine()
  const [busy, setBusy] = useState(false)
  const [setup, setSetup] = useState<string | null>(null)
  const [problem, setProblem] = useState<{
    text: string
    refused: JobRefusal[]
  } | null>(null)
  const chain = chainOf(jobs, jobId)
  const todo = chain.filter((j) => runOpen(j) && !j.runView?.approved)
  const blocks = todo.flatMap((job) => {
    const code = runApproveBlock(job)
    return code ? [{ job, code }] : []
  })
  const now = readOf(todo)
  const [read, setRead] = useState(now)
  // The switch was saved: its own change needs no second reading
  const [switched, setSwitched] = useState(false)
  if (switched && !busy) {
    setSwitched(false)
    if (now.core === read.core) setRead(now)
  }
  const changed =
    !busy &&
    !switched &&
    todo.length > 0 &&
    (now.core !== read.core || now.checks !== read.checks)
  const risky = todo.filter((j) => j.runView?.loosens || j.run?.check).length
  // The jobs the switch is for: not started, with a worktree to check, none
  // made by a schedule or a trigger
  const checkable = chain.filter(
    (j) => runOpen(j) && j.run?.worktree && !j.run.approvedFrom,
  )
  const later = checkable.filter((j) => j.after?.length)
  const on =
    later.length > 0 &&
    later.every((j) => j.run?.afterCheck) &&
    checkable.every((j) => j.run?.check)
  const unset = checkable.find((j) => !j.runView?.checkCommands?.length)
  // One list of commands for the whole chain, or each job's own when they
  // are of several repositories
  const checked = chain.filter((j) => runOpen(j) && j.run?.check)
  const oneCheck =
    new Set(checked.map((j) => j.runView?.checkSum)).size === 1
      ? checked[0]
      : undefined
  const act = async (run: () => Promise<void>) => {
    setBusy(true)
    setProblem(null)
    try {
      await run()
    } catch (err) {
      setProblem(
        err instanceof RequestError
          ? { text: serverErrorText(err, t), refused: err.refused ?? [] }
          : { text: t('jobs.run.failed'), refused: [] },
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={t('jobs.chain.title')}
      className="md:w-[40rem]"
    >
      <div className="flex flex-col gap-3 overflow-y-auto p-4 text-[12px]">
        {chain.length === 0 ? (
          <p className="m-0 text-fg-muted">{t('jobs.chain.none')}</p>
        ) : (
          <p className="m-0 text-fg-muted">{t('jobs.chain.intro')}</p>
        )}
        {later.length > 0 &&
          (unset && !on ? (
            <div className="flex flex-wrap items-center gap-2">
              <p className="m-0 min-w-0 flex-1 basis-48 text-fg-muted">
                {t('jobs.chain.noCheck')}
              </p>
              {jobWorkspace(unset) && (
                <Button size="sm" onClick={() => setSetup(jobWorkspace(unset))}>
                  {t('jobs.chain.noCheckOpen')}
                </Button>
              )}
            </div>
          ) : (
            <div className="flex items-center gap-3">
              <span className="flex min-w-0 flex-1 flex-col">
                <span id={switchId} className="text-[13px]">
                  {t('jobs.chain.allSwitch')}
                </span>
                <span className="text-fg-muted">
                  {t('jobs.chain.allSwitchHint')}
                </span>
              </span>
              <Switch
                checked={on}
                disabled={busy}
                labelledBy={switchId}
                onChange={() =>
                  void act(async () => {
                    try {
                      await setChainAfterCheck(
                        checkable.map((j) => j.id),
                        !on,
                      )
                    } finally {
                      setSwitched(true)
                    }
                  })
                }
              />
            </div>
          ))}
        <ol className="m-0 flex list-none flex-col gap-3 p-0">
          {chain.map((j, i) => {
            const { state, tone } = runState(j, t, locale)
            const open = runOpen(j)
            const refusal = problem?.refused.find((r) => r.id === j.id)
            return (
              <li
                key={j.id}
                data-testid="job-chain-item"
                className="flex flex-col gap-2 rounded-control border border-border px-3 py-2.5"
              >
                <h3 className="m-0 break-words text-[13px] font-semibold">
                  {i + 1}. {visibleUnsafe(j.title)}
                </h3>
                {jobWorkspace(j) && (
                  <p className="m-0 break-words text-fg-muted">
                    {t('jobs.card.workspace', {
                      name: workspaceName(jobWorkspace(j), groups),
                    })}
                  </p>
                )}
                {open && j.repo && (
                  <p className="m-0 break-all text-fg-muted">
                    {t('jobs.chain.repo', { path: markHiddenLine(j.repo) })}
                  </p>
                )}
                {j.run ? (
                  <>
                    <RunSummary run={j.run} />
                    {open && <RunFolder job={j} />}
                    <p className={`m-0 ${tone}`}>
                      {j.state === 'todo' ? state : t(JOB_STATE_WORDS[j.state])}
                    </p>
                  </>
                ) : (
                  <p
                    className={`m-0 ${open ? 'text-warning' : 'text-fg-muted'}`}
                  >
                    {open
                      ? t(errorKey('run_none'))
                      : t(JOB_STATE_WORDS[j.state])}
                  </p>
                )}
                {refusal && (
                  <p className="m-0 text-danger">{t(errorKey(refusal.code))}</p>
                )}
                {open && !!j.after?.length && (
                  <p className="m-0 break-words text-fg-muted">
                    {t(
                      j.run?.afterCheck
                        ? 'jobs.chain.afterCheck'
                        : 'jobs.chain.afterDone',
                      {
                        names: jobNames(j.after, jobs, NO_IDS, '').join(
                          LANGUAGES[locale].listComma,
                        ),
                      },
                    )}
                  </p>
                )}
                {open && on && j.run && !j.run.worktree && (
                  <p className="m-0 text-warning">
                    {t('jobs.chain.noWorktree')}
                  </p>
                )}
                {open && j.run && (
                  <>
                    {j.runView?.loosens && <RunLoosens />}
                    <RunCliStart job={j} />
                    {j.runView?.noResume && !j.runView.unsupported && (
                      <p className="m-0 text-fg-muted">
                        {t('jobs.run.noResume')}
                      </p>
                    )}
                    <RunPromptStart job={j} whole />
                    {j.run.check &&
                      (oneCheck ? (
                        <p className="m-0 text-fg-muted">
                          {t('jobs.chain.checked')}
                        </p>
                      ) : (
                        <RunCheckCommands view={j.runView} />
                      ))}
                    {j.runView?.preamble && (
                      <PreambleNote
                        text={j.runView.preamble}
                        v={j.runView.preambleV ?? 0}
                        via={j.runView.preambleVia}
                      />
                    )}
                  </>
                )}
              </li>
            )
          })}
        </ol>
        {oneCheck && <RunCheckCommands view={oneCheck.runView} />}
        {currentMachine() !== '' && todo.length > 0 && (
          <p className="m-0 text-fg-muted">
            {t('jobs.chain.onMachine', {
              machine: visibleUnsafe(machine.label),
            })}
          </p>
        )}
        {problem && (
          <p role="alert" className="m-0 text-danger">
            {problem.text}
          </p>
        )}
        {chain.length > 0 && todo.length === 0 && (
          <p role="status" className="m-0 text-success">
            {t('jobs.chain.allApproved')}
          </p>
        )}
        {blocks.length > 0 && (
          <div data-testid="job-chain-blocked" className="text-warning">
            <p className="m-0">{t('jobs.chain.blocked')}</p>
            <ul className="m-0 mt-1 flex flex-col gap-1 pl-5">
              {blocks.map(({ job, code }) => (
                <li key={job.id} className="break-words">
                  {t('jobs.chain.blockedJob', {
                    title: visibleUnsafe(job.title),
                    reason: t(
                      code === 'derived'
                        ? 'jobs.chain.derived'
                        : errorKey(code),
                    ),
                  })}
                </li>
              ))}
            </ul>
          </div>
        )}
        {todo.length > RUNS_APPROVE_MOST && (
          <p className="m-0 text-warning">
            {t('jobs.chain.tooMany', { most: RUNS_APPROVE_MOST })}
          </p>
        )}
        {changed && (
          <div className="flex flex-wrap items-center gap-2">
            <p
              role="alert"
              className="m-0 min-w-0 flex-1 basis-48 text-warning"
            >
              {t('jobs.chain.changed')}
            </p>
            <Button size="sm" onClick={() => setRead(now)}>
              {t('jobs.chain.changedRead')}
            </Button>
          </div>
        )}
        {todo.length > 0 && (
          <Button
            variant="primary"
            size="grow"
            className="flex-wrap pointer-fine:min-h-touch"
            disabled={
              busy ||
              changed ||
              blocks.length > 0 ||
              todo.length > RUNS_APPROVE_MOST
            }
            onClick={() => void act(() => approveRuns(todo))}
          >
            <span>{t('jobs.chain.approve', { count: todo.length })}</span>
            {risky > 0 && (
              <span className="font-normal">
                {openParen.trimStart()}
                {t('jobs.chain.risky', { count: risky })}
                {closeParen}
              </span>
            )}
          </Button>
        )}
      </div>
      {setup !== null && (
        <WorktreeSetupSheet
          groupId={setup}
          onClose={() => {
            setSetup(null)
            void reloadJobs()
          }}
        />
      )}
    </Sheet>
  )
}
