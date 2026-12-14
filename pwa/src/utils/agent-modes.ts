import type { StartAgentKind } from '../hooks/use-mux-api'
import type { MessageKey } from '../i18n/messages/en'

// The permission modes an agent starts or resumes in, as the server names
// them (server/agent_start_mode.go, agentModeFlags): the client sends a
// name, the server turns it into the agent's flags. loosens: the agent does
// more unasked (the server takes it only from a signed-in browser or the
// desktop app, never the CLI).

export type ClaudeStartMode =
  | 'default'
  | 'acceptEdits'
  | 'plan'
  | 'auto'
  | 'bypass'
export type CodexStartMode =
  | 'default'
  | 'read-only'
  | 'workspace-write'
  | 'bypass'
export type OpencodeStartMode = 'default' | 'auto'
export type AgentStartMode =
  | ClaudeStartMode
  | CodexStartMode
  | OpencodeStartMode

export interface AgentModeInfo {
  mode: AgentStartMode
  loosens: boolean
  label: MessageKey
}

export const AGENT_MODES: Record<StartAgentKind, readonly AgentModeInfo[]> = {
  claude: [
    { mode: 'default', loosens: false, label: 'chat.mode.default' },
    { mode: 'plan', loosens: false, label: 'chat.mode.plan' },
    { mode: 'acceptEdits', loosens: true, label: 'chat.mode.acceptEdits' },
    { mode: 'auto', loosens: true, label: 'chat.mode.auto' },
    { mode: 'bypass', loosens: true, label: 'chat.mode.bypass' },
  ],
  codex: [
    { mode: 'default', loosens: false, label: 'chat.mode.default' },
    { mode: 'read-only', loosens: false, label: 'chat.mode.readOnly' },
    {
      mode: 'workspace-write',
      loosens: true,
      label: 'chat.mode.workspaceWrite',
    },
    { mode: 'bypass', loosens: true, label: 'chat.mode.bypass' },
  ],
  opencode: [
    { mode: 'default', loosens: false, label: 'chat.mode.default' },
    { mode: 'auto', loosens: true, label: 'chat.mode.opencodeAuto' },
  ],
}

// The setting that holds each kind's default mode
export const AGENT_MODE_SETTING = {
  claude: 'agentStartModeClaude',
  codex: 'agentStartModeCodex',
  opencode: 'agentStartModeOpencode',
} as const satisfies Record<StartAgentKind, string>

// mode when kind has it, else default
export function agentModeOf(kind: StartAgentKind, mode: unknown): string {
  return AGENT_MODES[kind].some((m) => m.mode === mode)
    ? (mode as string)
    : 'default'
}

export function agentModeInfo(
  kind: StartAgentKind,
  mode: string,
): AgentModeInfo {
  return AGENT_MODES[kind].find((m) => m.mode === mode) ?? AGENT_MODES[kind][0]
}

// A setting's resolver: a mode kind has, else default
export function resolveAgentMode<K extends StartAgentKind>(kind: K) {
  return (value: unknown) => agentModeOf(kind, value)
}
