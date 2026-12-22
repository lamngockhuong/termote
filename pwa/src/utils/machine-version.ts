import { type MuxSnapshot, RequestError } from '../hooks/use-mux-api'
import { currentMachine } from './api-base'

// Whether the machine open in this page runs a Termote new enough for a
// feature: told by a flag in its caps, and by its answers where the flag did
// not say.

// The caps a machine reports for what its browsers may do through this
// server
export type MachineCap = 'bridgeRuns' | 'bridgeSchedules'

// ready: this server's own page, or a machine with the feature; old: a
// machine without it, to be updated; unknown: its caps are not read yet, so
// neither the feature nor the notice is shown
export type MachineSupport = 'ready' | 'old' | 'unknown'

export function machineSupport(
  cap: MachineCap,
  caps: MuxSnapshot['caps'],
  capsLoaded: boolean,
): MachineSupport {
  if (!currentMachine()) return 'ready'
  if (!capsLoaded) return 'unknown'
  return caps[cap] ? 'ready' : 'old'
}

// A 404 without a code from the machine open in this page: a Termote from
// before the route, whose catch-all answers so. The routes read this way all
// answer a coded error, and this server refuses a route it does not forward
// with machine_route_forbidden, so only an older machine gives this one. On
// this server the same answer is an older Termote too, but the page then
// comes from it and has nothing to explain.
export function olderMachine(err: unknown): boolean {
  return (
    currentMachine() !== '' &&
    err instanceof RequestError &&
    err.status === 404 &&
    !err.code
  )
}

// The same for a route an older machine has and keeps for its own browsers:
// it refuses it with machine_forbidden.
export function refusedByOlderMachine(err: unknown): boolean {
  return (
    olderMachine(err) ||
    (currentMachine() !== '' &&
      err instanceof RequestError &&
      err.code === 'machine_forbidden')
  )
}
