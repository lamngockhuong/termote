import { useEffect, useState } from 'react'
import { currentMachine, isMachineId } from '../utils/api-base'
import { MACHINES_CHANGED } from '../utils/desktop-tools'
import {
  mayPersist,
  onSignedOutElsewhere,
  onSignedOutHere,
} from '../utils/files-persist'
import {
  fetchMachines,
  type MachineInfo,
  type MachineList,
  RequestError,
} from './use-mux-api'

// How often the machines list is read while it shows a machine, and while
// it is empty (a machine added with the CLI shows up within this).
export const MACHINES_POLL = 5_000
export const MACHINES_IDLE_POLL = 30_000

// The list last read, kept for this tab (sessionStorage): opening another
// machine loads the page again (utils/api-base.ts), and the new page lists
// the machines from its first frame instead of adding them a moment later.
// Written as the page goes away, never once signed out, and forgotten on
// sign-out.
const SAVED_KEY = 'termote-machines'

const isSaved = (m: unknown): m is MachineInfo =>
  !!m &&
  typeof m === 'object' &&
  isMachineId((m as MachineInfo).id) &&
  typeof (m as MachineInfo).label === 'string' &&
  typeof (m as MachineInfo).status === 'string'

// The list kept for this tab, or none
export function savedMachines(): MachineInfo[] {
  try {
    const list: unknown = JSON.parse(sessionStorage.getItem(SAVED_KEY) ?? '[]')
    return Array.isArray(list) ? list.filter(isSaved) : []
  } catch {
    return []
  }
}

function saveMachines(list: MachineInfo[]) {
  if (!mayPersist()) return
  try {
    if (list.length) sessionStorage.setItem(SAVED_KEY, JSON.stringify(list))
    else sessionStorage.removeItem(SAVED_KEY)
  } catch {
    // Out of room: the next page reads the list as before
  }
}

function forgetMachines() {
  try {
    sessionStorage.removeItem(SAVED_KEY)
  } catch {
    // Nothing kept
  }
}

onSignedOutHere(forgetMachines)
onSignedOutElsewhere(forgetMachines)

// For tests: forget the list again on sign-out (resetFilesPersist drops
// the listeners).
export function resetSavedMachinesForTest() {
  forgetMachines()
  onSignedOutHere(forgetMachines)
  onSignedOutElsewhere(forgetMachines)
}

// The machines this server reaches (always this server's list, whatever
// machine is open), read at once and then every MACHINES_POLL while the page
// is visible; MACHINES_IDLE_POLL while there are none, or only disabled ones. A server without the
// route (404) is not asked again. A failed read keeps the last list. Settings
// of the desktop app adding, disabling or removing one (MACHINES_CHANGED) reads it at once.
// Until the first read, the list kept by the page before (savedMachines).
export function useMachines(): MachineInfo[] {
  return useMachineList().machines
}

// The same, with what the server says beside the list. Only the machines
// are kept for the next page: the network may be another by then.
export function useMachineList(): MachineList {
  const [list, setList] = useState<MachineList>(() => ({
    machines: savedMachines(),
  }))
  useEffect(() => {
    let alive = true
    let reading = false
    let stopped = false
    // The list changed during a read, which may hold what it was before
    let again = false
    let timer: ReturnType<typeof setTimeout> | undefined
    let last: MachineInfo[] = []
    // A list was read: only then does it replace the one kept
    let read = false
    const load = async () => {
      if (reading || stopped || document.hidden) return
      reading = true
      try {
        const answer = await fetchMachines()
        last = answer.machines
        read = true
        if (alive) setList(answer)
      } catch (err) {
        if (err instanceof RequestError && err.status === 404) stopped = true
      } finally {
        reading = false
      }
      if (again && alive) {
        again = false
        void load()
        return
      }
      if (alive && !stopped) {
        // A disabled machine's status does not change on its own
        const busy =
          last.some((m) => m.status !== 'disabled') || currentMachine() !== ''
        timer = setTimeout(load, busy ? MACHINES_POLL : MACHINES_IDLE_POLL)
      }
    }
    const onVisibility = () => {
      if (document.hidden) return
      clearTimeout(timer)
      void load()
    }
    const onChanged = () => {
      clearTimeout(timer)
      again = reading
      void load()
    }
    const onPageHide = () => {
      if (read) saveMachines(last)
    }
    void load()
    document.addEventListener('visibilitychange', onVisibility)
    window.addEventListener(MACHINES_CHANGED, onChanged)
    window.addEventListener('pagehide', onPageHide)
    return () => {
      alive = false
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
      window.removeEventListener(MACHINES_CHANGED, onChanged)
      window.removeEventListener('pagehide', onPageHide)
    }
  }, [])
  return list
}
