import { useCallback, useEffect, useRef, useState } from 'react'
import type { GateStatus } from '../utils/gate'
import { fetchGate, RequestError } from './use-mux-api'

// How often the Host sheet asks each machine for its load and queue
export const GATE_POLL = 5_000

export type GateState =
  | { is: 'loading' }
  | { is: 'ok'; gate: GateStatus }
  // Its Termote does not know the request
  | { is: 'old' }
  // No answer to show; code is this server's word for why, or one of LOST
  | { is: 'lost'; code: string }

// Why there is nothing to show, where the server gave no word for it
export const LOST = ['late', 'unreached', 'error', 'unreadable'] as const

function lostCode(err: unknown): string {
  if (err instanceof RequestError) return err.code || 'error'
  if (err instanceof DOMException && err.name === 'TimeoutError') return 'late'
  // What fetch throws when the network fails
  return err instanceof TypeError ? 'unreached' : 'unreadable'
}

// The load and the queue of the machine behind base (an /api/mux or
// /api/machines/<id>/mux), asked at once and GATE_POLL after each answer for
// as long as the component is mounted and the page visible. Each machine is
// asked on its own: a slow one holds up no other. again asks anew after a
// change; what a read going on brings is from before it, so that is dropped.
export function useGateStatus(base: string): {
  state: GateState
  again: () => void
} {
  const [state, setState] = useState<GateState>({ is: 'loading' })
  const ask = useRef<(() => void) | null>(null)
  const again = useCallback(() => ask.current?.(), [])
  useEffect(() => {
    let alive = true
    let reading = false
    let stale = false
    let timer: ReturnType<typeof setTimeout> | undefined
    const load = async () => {
      if (reading || document.hidden) return
      reading = true
      let next: GateState
      try {
        next = { is: 'ok', gate: await fetchGate(base) }
      } catch (err) {
        const known = err instanceof RequestError ? err : null
        next =
          known?.status === 404 && !known.code
            ? { is: 'old' }
            : { is: 'lost', code: lostCode(err) }
      }
      reading = false
      if (!alive) return
      if (stale) {
        stale = false
        void load()
        return
      }
      setState(next)
      timer = setTimeout(load, GATE_POLL)
    }
    const onVisibility = () => {
      if (document.hidden) return
      clearTimeout(timer)
      void load()
    }
    ask.current = () => {
      if (reading) stale = true
      else {
        clearTimeout(timer)
        void load()
      }
    }
    void load()
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      alive = false
      ask.current = null
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [base])
  return { state, again }
}
