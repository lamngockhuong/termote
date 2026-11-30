import { useEffect, useRef, useState } from 'react'

// How long the Chat view stays offered after its condition drops. The
// snapshot lags an agent's start or exit: on tmux a pane's process walk is
// cached for 3 s (agentTreeTTL, so a Claude Code that just started has no
// agent yet), on Herdr its foreground process name for 5 s (herdrProcFresh,
// so one that just quit is still named as running, with no agent).
export const CHAT_HOLD_MS = 6000
// While held, the snapshot is read this often, so the hold ends as soon as
// the server catches up instead of waiting for the next poll.
export const CHAT_HOLD_READ_MS = 1000

// Why the Chat is held: the pane had an agent that left (leaving), or it
// offered a start and something that is not a shell now runs (starting).
export type ChatHold = 'starting' | 'leaving'

interface Seen {
  pane: string
  offered: boolean
  agent: boolean
  hold?: ChatHold
}

// The hold of the Chat view of the pane on screen: set when the Chat stops
// being offered (offered turns false) for the same pane, until it is offered
// again, ms pass or another pane shows. Nothing carries over to another
// pane. onRead runs every readEvery ms while held.
export function useChatHold(
  pane: string,
  offered: boolean,
  agent: boolean,
  onRead?: () => void,
  ms = CHAT_HOLD_MS,
  readEvery = CHAT_HOLD_READ_MS,
): ChatHold | undefined {
  const [seen, setSeen] = useState<Seen>({ pane, offered, agent })
  // Derived while rendering, so no frame ever renders without the Chat
  if (seen.pane !== pane || seen.offered !== offered || seen.agent !== agent) {
    let hold: ChatHold | undefined
    if (seen.pane === pane && !offered) {
      hold =
        seen.hold ??
        (seen.offered ? (seen.agent ? 'leaving' : 'starting') : undefined)
    }
    setSeen({ pane, offered, agent, hold })
  }
  const hold = seen.pane === pane ? seen.hold : undefined

  const onReadRef = useRef(onRead)
  onReadRef.current = onRead
  const held = !!hold
  useEffect(() => {
    if (!held) return
    // Cleared with the hold, so it only ever ends one
    const end = setTimeout(
      () => setSeen((s) => ({ ...s, hold: undefined })),
      ms,
    )
    const read = setInterval(() => onReadRef.current?.(), readEvery)
    return () => {
      clearTimeout(end)
      clearInterval(read)
    }
  }, [held, ms, readEvery])
  return hold
}
