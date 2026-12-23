import { RotateCw } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import {
  getSetupLog,
  RequestError,
  type SetupRunRef,
} from '../hooks/use-mux-api'
import { useSetupRun } from '../hooks/use-worktree-setup'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { runRunning } from '../utils/worktree-setup'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'
import { SetupRunChip, type SetupRunKind } from './worktree-setup-status'

const LOG_TITLES: Record<SetupRunKind, MessageKey> = {
  setup: 'worktree.log.setup',
  teardown: 'worktree.log.teardown',
  check: 'worktree.log.check',
}

interface Props {
  run: SetupRunRef
  kind: SetupRunKind
  // The worktree's branch (or folder), unsafe characters already marked
  name: string
  onClose: () => void
}

// The log of one setup, teardown or check run, as plain text in a scrolling <pre>:
// never rendered as HTML. While the run goes on its state is read again and
// Reload reads the log again; it is read once more when the run ends.
export function WorktreeSetupLogSheet({ run, kind, name, onClose }: Props) {
  const { t } = useT()
  const now = useSetupRun(run)
  const running = runRunning(now)
  const [log, setLog] = useState<string>()
  const [problem, setProblem] = useState<string>()
  const [reading, setReading] = useState(false)
  const live = useRef(true)
  useEffect(() => {
    live.current = true
    return () => {
      live.current = false
    }
  }, [])
  const read = useCallback(async () => {
    setReading(true)
    try {
      const text = await getSetupLog(run.runId)
      if (!live.current) return
      setLog(text)
      setProblem(undefined)
    } catch (err) {
      if (!live.current) return
      setProblem(
        err instanceof RequestError && err.code
          ? serverErrorText(err, t)
          : t('worktree.log.failed'),
      )
    } finally {
      if (live.current) setReading(false)
    }
  }, [run.runId, t])
  // On open, and once more when the run ends
  useEffect(() => {
    void running
    void read()
  }, [read, running])
  return (
    <Sheet isOpen onClose={onClose} title={t(LOG_TITLES[kind])}>
      <div className="flex min-h-0 flex-col gap-3 p-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="min-w-0 break-all font-term text-[12px] text-fg-muted">
            {name}
          </span>
          <SetupRunChip run={now} kind={kind} />
          {running && (
            <Button
              size="sm"
              disabled={reading}
              onClick={() => void read()}
              className="ml-auto"
            >
              <RotateCw size={13} aria-hidden="true" />
              {t('worktree.log.reload')}
            </Button>
          )}
        </div>
        {problem && (
          <p role="alert" className="m-0 text-sm text-danger">
            {problem}
          </p>
        )}
        {log === undefined && !problem && (
          <p className="m-0 text-sm text-fg-muted">
            {t('worktree.log.reading')}
          </p>
        )}
        {log !== undefined &&
          (log === '' ? (
            <p className="m-0 text-sm text-fg-muted">
              {t('worktree.log.empty')}
            </p>
          ) : (
            <pre
              data-testid="setup-log"
              className="m-0 max-h-[60vh] overflow-auto whitespace-pre rounded-control bg-surface-raised p-3 font-term text-[12px] leading-normal ui-terminal:bg-bg"
            >
              {visibleUnsafe(log, true)}
            </pre>
          ))}
      </div>
    </Sheet>
  )
}
