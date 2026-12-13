import { useCallback, useMemo, useSyncExternalStore } from 'react'
import { chatInputAgent, subagentAgent } from '../chat-agents'
import { runningSubagents } from '../components/chat-subagents'
import { flattenSubagents } from '../components/subagent-tree'
import type { AgentStatus } from '../types/session'
import { useOutgoing } from '../utils/chat-outgoing'
import { useAgentActivity } from './use-agent-prompt'
import type { BackgroundCommand } from './use-mux-api'
import { useSubagents } from './use-subagents'

// What runs beside a Chat conversation, for the composer's chip and the card
// it opens (Settings → Appearance → Running work in the composer): what a
// finished turn left running in the background, as the terminal counts it
// ("1 shell, 1 monitor"), and the subagents still running.
export interface ChatRunning {
  // The terminal's words for what runs in the background, while the turn is
  // done, no dialog asks and no message just sent waits for the agent
  what?: string
  // The background commands the server read from the transcript as still
  // running, newest first: only while the terminal says some run, so one
  // whose end was never written (its Claude Code exited) is not kept
  commands: BackgroundCommand[]
  // The running subagents, with the ones above a running one kept for their
  // place in the tree, and how many run
  subagents: ReturnType<typeof runningSubagents>
  subagentCount: number
}

export function useChatRunning(
  paneId: string | undefined,
  agentName: string | undefined,
  status: AgentStatus | undefined,
): ChatRunning {
  const { activity, dialog } = useAgentActivity(
    chatInputAgent(agentName) ? paneId : undefined,
    status,
  )
  // Sent, the agent not working yet: its working row shows in the
  // conversation instead
  const sent = useOutgoing(paneId).some((o) => o.state === 'sent')
  const what =
    status !== 'working' && !dialog && !sent ? activity?.background : undefined
  // The tree also lists the background commands
  const subagentsShown = subagentAgent(agentName)
  const { tree } = useSubagents(
    paneId ?? '',
    !!paneId && (subagentsShown || !!what),
  )
  const subagents = useMemo(
    () => runningSubagents(subagentsShown ? (tree?.nodes ?? []) : []),
    [tree, subagentsShown],
  )
  const subagentCount = flattenSubagents(subagents).filter(
    (n) => n.status === 'running',
  ).length
  const listed = tree?.commands
  const commands = useMemo(
    () => (what && listed ? [...listed].reverse() : []),
    [what, listed],
  )
  return { what, commands, subagents, subagentCount }
}

// Whether a pane's card is open: the chip in the composer opens it, the card
// above the composer (in the conversation's view) shows it.
const open = new Map<string, boolean>()
const listeners = new Set<() => void>()

function subscribe(fn: () => void) {
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
  }
}

export function useChatRunningOpen(
  paneId: string | undefined,
): [boolean, (value: boolean) => void] {
  const value = useSyncExternalStore(subscribe, () =>
    paneId ? !!open.get(paneId) : false,
  )
  const set = useCallback(
    (v: boolean) => {
      if (!paneId || !!open.get(paneId) === v) return
      open.set(paneId, v)
      for (const fn of listeners) fn()
    },
    [paneId],
  )
  return [value, set]
}

// Forgets every card's state (tests).
export function resetChatRunningOpen() {
  open.clear()
}
