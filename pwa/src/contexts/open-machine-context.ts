import { createContext, useContext } from 'react'
import type { MuxSnapshot } from '../hooks/use-mux-api'
import {
  type MachineCap,
  type MachineSupport,
  machineSupport,
} from '../utils/machine-version'

// What the parts far below App read of the server the page works on: a
// machine's when one is open, else this server's
export interface OpenMachine {
  caps: MuxSnapshot['caps']
  // caps holds a snapshot's, not the defaults before the first one
  capsLoaded: boolean
  // The open machine's label as the user wrote it, '' on this server
  label: string
  // Opens Settings where the open machine's Termote is updated
  openUpdates?: () => void
}

export const OpenMachineContext = createContext<OpenMachine>({
  caps: { clientSideSelect: false, copyMode: true },
  capsLoaded: false,
  label: '',
})

export const useOpenMachine = () => useContext(OpenMachineContext)

// Whether the server the page works on takes cap's requests from here
export function useMachineSupport(cap: MachineCap): MachineSupport {
  const { caps, capsLoaded } = useOpenMachine()
  return machineSupport(cap, caps, capsLoaded)
}
