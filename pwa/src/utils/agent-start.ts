import type { MuxInfo } from '../hooks/use-local-sessions'
import type { Session } from '../types/session'
import { isShell } from './shells'

// The foreground process of the pane the tab streams. A Session carries
// only its panes' commands.
export function paneCommand(session: Session): string | undefined {
  return session.panes?.find((p) => p.id === session.paneId)?.command
}

// An agent can be started in the pane: the server can, no agent runs there
// and the pane shows only its shell.
export function canStartAgent(mux: MuxInfo, session: Session): boolean {
  return (
    !!mux.caps.agentStart &&
    !!session.paneId &&
    !session.hasAgent &&
    isShell(paneCommand(session))
  )
}

// A session of the history can be resumed in the pane itself: the server
// runs tasks (it types the command line as it types a task's) and the pane
// shows only its shell, no agent; or the pane runs Claude Code or Codex
// waiting at its prompt (resumeHereAgent), where the server sends its
// /resume.
export function canResumeHere(mux: MuxInfo, session: Session): boolean {
  if (!mux.caps.tasks || !session.paneId) return false
  if (!session.hasAgent) return isShell(paneCommand(session))
  return !!mux.caps.agentChat && resumeHereAgent(session) !== undefined
}

// The agent of the pane the tab streams that opens a session of its own
// kind with its own command (/resume <id>): Claude Code or Codex waiting at
// its prompt. A working Claude Code would take the command into its queue,
// a working Codex refuses it.
export function resumeHereAgent(
  session: Session,
): 'claude' | 'codex' | undefined {
  const pane = session.panes?.find((p) => p.id === session.paneId)
  const agent = pane?.hasAgent ? pane.agentName : undefined
  if (agent !== 'claude' && agent !== 'codex') return undefined
  return pane?.agentStatus === 'idle' || pane?.agentStatus === 'done'
    ? agent
    : undefined
}
