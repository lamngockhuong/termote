import { useCallback, useMemo, useSyncExternalStore } from 'react'
import { chatInputAgent, subagentAgent } from '../chat-agents'
import { runningSubagents } from '../components/chat-subagents'
import { flattenSubagents } from '../components/subagent-tree'
import type { AgentStatus } from '../types/session'
import { useOutgoing } from '../utils/chat-outgoing'
import { useAgentActivity } from './use-agent-prompt'
import type { BackgroundCommand, SubagentNode } from './use-mux-api'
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
  // Whether anything above runs
  running: boolean
  // The background commands and subagents that ended, the last to end
  // first, at most CHAT_ENDED_MAX
  ended: ChatEnded[]
}

// A background command or a subagent that ended
export type ChatEnded = {
  key: string
  status: 'done' | 'stopped' | 'error'
  startTs?: string
  endTs?: string
} & (
  | { command: BackgroundCommand; node?: undefined }
  | { node: SubagentNode; command?: undefined }
)

export const CHAT_ENDED_MAX = 10

// What ended in a tree: its ended commands and every subagent not running,
// the last to end first (one whose end has no time, after those). The
// server writes both times in one format: they sort as text.
export function chatEnded(
  commands: readonly BackgroundCommand[],
  nodes: readonly SubagentNode[],
): ChatEnded[] {
  const out: ChatEnded[] = [
    ...commands.flatMap((c) =>
      c.status
        ? [
            {
              key: `c:${c.id}`,
              status: c.status,
              startTs: c.startTs,
              endTs: c.endTs,
              command: c,
            },
          ]
        : [],
    ),
    ...flattenSubagents(nodes).flatMap((n) =>
      n.status === 'running'
        ? []
        : [
            {
              key: `s:${n.id}`,
              status: n.status,
              startTs: n.startTs,
              endTs: n.endTs,
              node: n,
            },
          ],
    ),
  ]
  out.sort((a, b) => (b.endTs ?? '').localeCompare(a.endTs ?? ''))
  return out.slice(0, CHAT_ENDED_MAX)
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
  const ended = useMemo(
    () =>
      chatEnded(tree?.ended ?? [], subagentsShown ? (tree?.nodes ?? []) : []),
    [tree, subagentsShown],
  )
  return {
    what,
    commands,
    subagents,
    subagentCount,
    running: !!what || subagentCount > 0,
    ended,
  }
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
