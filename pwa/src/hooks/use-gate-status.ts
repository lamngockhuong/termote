import { useEffect, useState } from 'react'
import type { GateStatus } from '../utils/gate'
import { fetchGate, RequestError } from './use-mux-api'

// How often the Host sheet asks each machine for its load and queue
export const GATE_POLL = 5_000

export type GateState =
  | { is: 'loading' }
  | { is: 'ok'; gate: GateStatus }
  // Its Termote does not know the request
  | { is: 'old' }
  // No answer to show; code is this server's word for why, 'late' for none in
  // time, '' for one that cannot be read
  | { is: 'lost'; code: string }

const isLate = (err: unknown) =>
  err instanceof DOMException && err.name === 'TimeoutError'

// The load and the queue of the machine behind base (an /api/mux or
// /api/machines/<id>/mux), asked at once and GATE_POLL after each answer for
// as long as the component is mounted and the page visible. Each machine is
// asked on its own: a slow one holds up no other.
export function useGateStatus(base: string): GateState {
  const [state, setState] = useState<GateState>({ is: 'loading' })
  useEffect(() => {
    let alive = true
    let reading = false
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
            : { is: 'lost', code: known?.code || (isLate(err) ? 'late' : '') }
      }
      reading = false
      if (!alive) return
      setState(next)
      timer = setTimeout(load, GATE_POLL)
    }
    const onVisibility = () => {
      if (document.hidden) return
      clearTimeout(timer)
      void load()
    }
    void load()
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      alive = false
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [base])
  return state
}
