import { useCallback, useEffect, useRef, useState } from 'react'
import { type LanNetworkView, shownLanView } from '../utils/lan-network'
import {
  blockUnknownLan,
  fetchLanNetwork,
  forgetLanNetwork,
  RequestError,
} from './use-mux-api'

// How a change of the LAN networks ended when the server did not refuse it:
// done; lost, no answer and nothing tells how it ended: the server is not
// reached any more, as when the change blocked this device, or no longer
// tells its networks; undone, it closed but the server says nothing changed
export type LanChange = 'done' | 'lost' | 'undone'

export interface LanNetworkState {
  // null: nothing to show (not read yet, or fetchLanNetwork's reasons)
  view: LanNetworkView | null
  // They throw the server's refusal (RequestError)
  setBlock: (on: boolean) => Promise<LanChange>
  forget: (id: string) => Promise<LanChange>
  // Reads them again; a failed read keeps what was shown
  refresh: () => void
}

// The networks --lan is trusted on, read when enabled (Settings opens),
// again when version changes (the banner's network) and after each change.
// onChanged: the server took a change, so the banner may differ.
export function useLanNetwork(
  enabled: boolean,
  version: string,
  onChanged?: () => void,
): LanNetworkState {
  const [view, setView] = useState<LanNetworkView | null>(null)
  // Only the latest read or change lands
  const seqRef = useRef(0)
  const changeRef = useRef(0)
  const changedRef = useRef(onChanged)
  changedRef.current = onChanged

  // Resolves to the answer, rejects when the server is not reached
  const read = useCallback(async () => {
    const seq = ++seqRef.current
    const v = await fetchLanNetwork()
    if (seq === seqRef.current) setView(v)
    return v
  }, [])

  const refresh = useCallback(() => {
    read().catch(() => {})
  }, [read])

  // biome-ignore lint/correctness/useExhaustiveDependencies: version asks for another read
  useEffect(() => {
    if (enabled) refresh()
  }, [enabled, version, refresh])

  const change = useCallback(
    async (
      call: () => Promise<LanNetworkView>,
      took: (v: LanNetworkView) => boolean,
    ): Promise<LanChange> => {
      const mine = ++changeRef.current
      const seq = ++seqRef.current
      try {
        const v = shownLanView(await call())
        if (mine === changeRef.current) {
          setView(v)
          // A read begun meanwhile may tell what was before the change
          if (seq !== seqRef.current) read().catch(() => {})
        }
      } catch (err) {
        if (err instanceof RequestError) {
          read().catch(() => {})
          throw err
        }
        // No answer: what the server says now tells how it ended
        let now: LanNetworkView | null
        try {
          now = await read()
        } catch {
          return 'lost'
        }
        if (!now) return 'lost'
        if (!took(now)) return 'undone'
      }
      changedRef.current?.()
      return 'done'
    },
    [read],
  )

  const setBlock = useCallback(
    (on: boolean) =>
      change(
        () => blockUnknownLan(on),
        (v) => v.block === on,
      ),
    [change],
  )
  const forget = useCallback(
    (id: string) =>
      change(
        () => forgetLanNetwork(id),
        (v) => !v.networks.some((n) => n.id === id),
      ),
    [change],
  )
  return { view, setBlock, forget, refresh }
}
