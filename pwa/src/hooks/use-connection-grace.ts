import { useEffect, useState } from 'react'
import type { ConnectionState } from '../components/connection-indicator'

// How long a lost connection is shown as connecting before it is said to be
// down: `termote restart` and `termote update` are back within it.
export const CONNECTION_GRACE_MS = 4000

// The state to show for state. A connection that was up and is being retried
// reads as connecting for CONNECTION_GRACE_MS, counted from the first loss
// until it is up again, not from each failed retry. Shown as it is: a
// connection never up yet, and one not retried on its own (evicted, exited).
// stream names the connection state is about: another one starts as never up,
// whatever the one before it was.
export function useConnectionGrace(
  state: ConnectionState,
  stream?: string,
): ConnectionState {
  // up: a loss now is hidden; waiting: hidden, the time runs; over: shown
  const [phase, setPhase] = useState<'up' | 'waiting' | 'over'>('over')
  // Reset while rendering, so no render shows the new one with the old phase
  const [phaseOf, setPhaseOf] = useState(stream)
  if (phaseOf !== stream) {
    setPhaseOf(stream)
    setPhase('over')
  }
  const lost = state === 'disconnected' || state === 'error'

  useEffect(() => {
    if (state === 'connected') setPhase('up')
    else if (lost) setPhase((p) => (p === 'up' ? 'waiting' : p))
  }, [state, lost])

  useEffect(() => {
    if (phase !== 'waiting') return
    const timer = setTimeout(() => setPhase('over'), CONNECTION_GRACE_MS)
    return () => clearTimeout(timer)
  }, [phase])

  return lost && phase !== 'over' ? 'connecting' : state
}
