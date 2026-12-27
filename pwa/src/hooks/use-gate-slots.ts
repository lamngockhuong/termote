import { useCallback, useEffect, useRef, useState } from 'react'
import type { GateSlots, GateStatus } from '../utils/gate'
import { fetchGateSlots, RequestError, saveGateSlots } from './use-mux-api'

// How a save ended: failed: nothing was saved; unsure: no answer told; else
// the server's word for a refusal
export type GateSaveState =
  | { is: 'idle' | 'saving' | 'saved' | 'failed' | 'unsure' }
  | { is: 'refused'; code: string }

export interface GateSlotsControl {
  // null: not known yet, not told, or a Termote that does not know the request
  slots: GateSlots | null
  save: GateSaveState
  // Sets the number, or the machine's default (null); true once it is saved
  set: (slots: number | null) => Promise<boolean>
  // Reads them anew: a status does not tell who set the number
  refresh: () => void
}

function saveStateOf(err: unknown): GateSaveState {
  if (!(err instanceof RequestError)) return { is: 'unsure' }
  if (err.code) return { is: 'refused', code: err.code }
  // A proxy on the way (502, 504, 524) does not know what became of it
  return { is: err.status > 500 ? 'unsure' : 'failed' }
}

// How many heavy commands run at once on the machine behind base. It is not
// polled: gate, the latest status, says when to ask: at the first one, until
// an answer came, after a read that failed, and once its limit is another one,
// which somebody else set.
// A view-only device gets no commands in it, and must not ask. The caller
// mounts it anew for another machine.
export function useGateSlots(
  base: string,
  gate: GateStatus | null,
): GateSlotsControl {
  const [slots, setSlots] = useState<GateSlots | null>(null)
  const [save, setSave] = useState<GateSaveState>({ is: 'idle' })
  const alive = useRef(false)
  const known = useRef<number | null>(null)
  // Its Termote does not know the request
  const old = useRef(false)
  const reading = useRef(false)
  const saving = useRef(false)
  // Counts the starts and ends of saves: a read that began before one may
  // hold the old number, and no longer counts as the one going on
  const turn = useRef(0)

  const take = useCallback((next: GateSlots) => {
    if (!alive.current) return
    known.current = next.slots
    setSlots(next)
  }, [])

  const read = useCallback(async () => {
    const at = turn.current
    reading.current = true
    try {
      const next = await fetchGateSlots(base)
      if (at === turn.current) take(next)
    } catch (err) {
      if (err instanceof RequestError && err.status === 404 && !err.code)
        old.current = true
      if (at === turn.current) known.current = null
    }
    if (at === turn.current) reading.current = false
  }, [base, take])

  const refresh = useCallback(() => {
    if (!old.current && !reading.current && !saving.current) void read()
  }, [read])

  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])

  useEffect(() => {
    if (!gate?.commands) return
    // Settings that cannot be read: the limit is a stand-in
    if (gate.missing.some((m) => m.what === 'settings')) return
    if (gate.slots.limit !== known.current) refresh()
  }, [gate, refresh])

  const set = useCallback(
    async (value: number | null) => {
      if (saving.current) return false
      saving.current = true
      turn.current++
      setSave({ is: 'saving' })
      let end: GateSaveState = { is: 'saved' }
      let next: GateSlots | null = null
      try {
        next = await saveGateSlots(base, value)
      } catch (err) {
        end = saveStateOf(err)
      }
      saving.current = false
      reading.current = false
      turn.current++
      if (next) take(next)
      if (alive.current) {
        setSave(end)
        if (!next) void read()
      }
      return next !== null
    },
    [base, read, take],
  )
  return { slots, save, set, refresh }
}
