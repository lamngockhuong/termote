import { useCallback, useEffect, useRef, useState } from 'react'
import {
  MAX_TEARDOWN_MS,
  runRunning,
  teardownMs,
} from '../utils/worktree-setup'
import {
  getSetupRun,
  getWorktreeSetup,
  RequestError,
  type SetupRunRef,
  type WorktreeSetupInfo,
} from './use-mux-api'

// How often a running setup's state is read again
export const SETUP_POLL_MS = 2000

// Reads the worktree setup of groupId's repository while enabled. problem:
// the refusal's code ('' for a failure without one). set replaces what was
// read (after a save); reload reads it again.
export function useWorktreeSetupInfo(
  groupId: string,
  enabled: boolean,
  load: (groupId: string) => Promise<WorktreeSetupInfo> = getWorktreeSetup,
) {
  const [info, setInfo] = useState<WorktreeSetupInfo>()
  const [problem, setProblem] = useState<string>()
  const [reads, setReads] = useState(0)
  useEffect(() => {
    void reads
    if (!enabled) return
    let live = true
    load(groupId).then(
      (i) => {
        if (!live) return
        setInfo(i)
        setProblem(undefined)
      },
      (err) => {
        if (live) setProblem(err instanceof RequestError ? err.code : '')
      },
    )
    return () => {
      live = false
    }
  }, [groupId, enabled, load, reads])
  const reload = useCallback(() => setReads((n) => n + 1), [])
  return { info, problem, set: setInfo, reload }
}

// Calls onChange with run's state every SETUP_POLL_MS while it runs, until
// it ends or the returned function is called. A failed read is tried again
// at the next tick; a run the server no longer knows ends the polling.
export function pollSetupRun(
  runId: string,
  onChange: (run: SetupRunRef) => void,
  read: (runId: string) => Promise<SetupRunRef> = getSetupRun,
): () => void {
  let live = true
  let timer: ReturnType<typeof setTimeout> | undefined
  const tick = () => {
    timer = setTimeout(async () => {
      try {
        const run = await read(runId)
        if (!live) return
        onChange(run)
        if (runRunning(run)) tick()
      } catch (err) {
        if (!live) return
        if (!(err instanceof RequestError && err.code === 'not_found')) tick()
      }
    }, SETUP_POLL_MS)
  }
  tick()
  return () => {
    live = false
    clearTimeout(timer)
  }
}

// run as it is now: read again every SETUP_POLL_MS while it runs. A new run
// given (another id or state) replaces the one followed.
export function useSetupRun(
  run: SetupRunRef,
  read?: (runId: string) => Promise<SetupRunRef>,
): SetupRunRef
export function useSetupRun(
  run: SetupRunRef | undefined,
  read?: (runId: string) => Promise<SetupRunRef>,
): SetupRunRef | undefined
export function useSetupRun(
  run: SetupRunRef | undefined,
  read?: (runId: string) => Promise<SetupRunRef>,
): SetupRunRef | undefined {
  const [now, setNow] = useState(run)
  const [given, setGiven] = useState(run)
  if (given !== run) {
    setGiven(run)
    setNow(run)
  }
  const runId = now?.runId
  const running = runRunning(now)
  useEffect(() => {
    if (!runId || !running) return
    return pollSetupRun(runId, setNow, read)
  }, [runId, running, read])
  return now
}

// How much longer a remove or a job finish of a worktree of groupId's
// repository may take for its teardown: none without a setup, the longest a
// teardown can take when the setup cannot be read.
export async function teardownAllowance(
  groupId: string | undefined,
  load: (groupId: string) => Promise<WorktreeSetupInfo> = getWorktreeSetup,
): Promise<number> {
  if (!groupId) return 0
  try {
    return teardownMs((await load(groupId)).entry)
  } catch (err) {
    const none =
      err instanceof RequestError &&
      ['worktree_setup_unavailable', 'not_git', 'unsupported'].includes(
        err.code,
      )
    return none ? 0 : MAX_TEARDOWN_MS
  }
}

// follow(runId, name) reads a run every SETUP_POLL_MS until it ends, then
// calls onEnd with it; every run followed stops being read on unmount.
export function useSetupRunFollower(
  onEnd: (run: SetupRunRef, name: string) => void,
  read?: (runId: string) => Promise<SetupRunRef>,
): (runId: string, name: string) => void {
  const stops = useRef(new Set<() => void>())
  const onEndRef = useRef(onEnd)
  onEndRef.current = onEnd
  useEffect(() => {
    const all = stops.current
    return () => {
      for (const stop of all) stop()
      all.clear()
    }
  }, [])
  return useCallback(
    (runId: string, name: string) => {
      const stop = pollSetupRun(
        runId,
        (run) => {
          if (runRunning(run)) return
          stops.current.delete(stop)
          onEndRef.current(run, name)
        },
        read,
      )
      stops.current.add(stop)
    },
    [read],
  )
}
