import { LoaderCircle, RotateCw, ScrollText } from 'lucide-react'
import { useState } from 'react'
import {
  RequestError,
  rerunWorktreeSetup,
  type SetupRunRef,
  type SetupRunState,
  type Worktree,
} from '../hooks/use-mux-api'
import { useSetupRun } from '../hooks/use-worktree-setup'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { runRunning } from '../utils/worktree-setup'
import { Button } from './ui/button'
import { IconMotion } from './ui/icon-motion'

export type SetupRunKind = 'setup' | 'teardown' | 'check'

const KIND_WORDS: Record<SetupRunKind, MessageKey> = {
  setup: 'worktree.run.setup',
  teardown: 'worktree.run.teardown',
  check: 'worktree.run.check',
}

const STATE_WORDS: Record<SetupRunState, MessageKey> = {
  running: 'worktree.state.running',
  ok: 'worktree.state.ok',
  failed: 'worktree.state.failed',
  timeout: 'worktree.state.timeout',
  stopped: 'worktree.state.stopped',
  interrupted: 'worktree.state.interrupted',
}

// A run's state in words: "done with warnings (2 refused)", "failed (exit 1)"
export function setupStateWords(
  run: SetupRunRef,
  t: Translate<MessageKey>,
): string {
  const warnings = run.warnings ?? 0
  if (run.state === 'ok' && warnings > 0)
    return t('worktree.state.okWarnings', { count: warnings })
  if (run.state === 'failed' && run.exit !== undefined)
    return t('worktree.state.failedExit', { code: run.exit })
  return t(STATE_WORDS[run.state])
}

// "Setup: done", "Teardown: timed out"
export function setupRunText(
  run: SetupRunRef,
  kind: SetupRunKind,
  t: Translate<MessageKey>,
): string {
  return t('worktree.run.chip', {
    kind: t(KIND_WORDS[kind]),
    state: setupStateWords(run, t),
  })
}

// How a run's end reads: fine, worth a look, or failed
export function setupRunTone(
  run: SetupRunRef,
): 'running' | 'ok' | 'warning' | 'danger' {
  switch (run.state) {
    case 'running':
      return 'running'
    case 'ok':
      return (run.warnings ?? 0) > 0 ? 'warning' : 'ok'
    case 'failed':
    case 'timeout':
      return 'danger'
    default:
      return 'warning'
  }
}

const TONE_CLASSES = {
  running: 'border-border text-fg-muted',
  ok: 'border-success/40 text-success',
  warning: 'border-warning/50 text-warning',
  danger: 'border-danger/50 text-danger',
} as const

// A run's state as a small chip, with a spinner while it runs. Never its
// output: a view-only device sees this too. stateOnly leaves out the kind,
// where a label beside the chip already names it.
export function SetupRunChip({
  run,
  kind,
  stateOnly = false,
}: {
  run: SetupRunRef
  kind: SetupRunKind
  stateOnly?: boolean
}) {
  const { t } = useT()
  const tone = setupRunTone(run)
  return (
    <span
      data-testid={`setup-chip-${kind}`}
      data-state={run.state}
      className={`inline-flex items-center gap-1 rounded-full border px-2 text-[11px] ${TONE_CLASSES[tone]}`}
    >
      {tone === 'running' && (
        <IconMotion motion="spin">
          <LoaderCircle size={11} aria-hidden="true" />
        </IconMotion>
      )}
      {stateOnly ? setupStateWords(run, t) : setupRunText(run, kind, t)}
    </span>
  )
}

interface RowProps {
  groupId: string
  worktree: Worktree
  // This browser may run the setup again (canGrant) and the repository has
  // a setup to run
  canRerun: boolean
  // Opens a run's log; absent where the log cannot be read (a view-only
  // device, which the log route refuses)
  onLog?: (run: SetupRunRef, kind: SetupRunKind, name: string) => void
}

// One linked worktree's setup in the worktree list, below its open button in
// the same card: its state (read again while it runs), its log, and Rerun
// setup for a browser that may change it. The list says once what a rerun
// does (worktree.run.rerunNote). No teardown is ever run again from here.
export function WorktreeSetupRow({
  groupId,
  worktree,
  canRerun,
  onLog,
}: RowProps) {
  const { t } = useT()
  const [started, setStarted] = useState<SetupRunRef>()
  const run = useSetupRun(started ?? worktree.setup)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string>()
  const branch = worktree.branch ?? ''
  const path = worktree.path ?? ''
  const name = visibleUnsafe(branch || path)
  if (!run && !canRerun) return null
  const rerun = async () => {
    setBusy(true)
    setProblem(undefined)
    try {
      const s = await rerunWorktreeSetup({
        groupId,
        path,
        branch,
      })
      setStarted({ runId: s.runId, state: s.state, warnings: s.warnings })
    } catch (err) {
      setProblem(
        err instanceof RequestError && err.code
          ? serverErrorText(err, t)
          : t('worktree.run.rerunFailed'),
      )
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="flex flex-col gap-1 border-t border-border py-1.5 pr-1 pl-3">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        {run && <SetupRunChip run={run} kind="setup" />}
        <div className="ml-auto flex flex-wrap items-center justify-end gap-1">
          {run && onLog && (
            <Button
              size="sm"
              variant="onSurface"
              onClick={() => onLog(run, 'setup', name)}
              aria-label={t('worktree.run.setupLogFor', { name })}
            >
              <ScrollText size={14} aria-hidden="true" />
              {t('worktree.run.log')}
            </Button>
          )}
          {canRerun && branch && path && (
            <Button
              size="sm"
              variant="onSurface"
              disabled={busy || runRunning(run)}
              onClick={() => void rerun()}
              aria-label={t('worktree.run.rerunFor', { name })}
            >
              <RotateCw size={14} aria-hidden="true" />
              {t('worktree.run.rerun')}
            </Button>
          )}
        </div>
      </div>
      {problem && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
    </div>
  )
}
