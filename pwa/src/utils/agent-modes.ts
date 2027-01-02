import type { StartAgentKind } from '../hooks/use-mux-api'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'

// The permission modes an agent starts or resumes in, as the server names
// them (server/agent_start_mode.go, agentModeFlags): the client sends a
// name, the server turns it into the agent's flags. loosens: the agent does
// more unasked (the server takes it only from a signed-in browser or the
// desktop app, never the CLI).

export type ClaudeStartMode =
  'default' | 'acceptEdits' | 'plan' | 'auto' | 'bypass'
export type CodexStartMode =
  'default' | 'read-only' | 'workspace-write' | 'bypass'
export type OpencodeStartMode = 'default' | 'auto'
export type AgentStartMode =
  ClaudeStartMode | CodexStartMode | OpencodeStartMode

export interface AgentModeInfo {
  mode: AgentStartMode
  loosens: boolean
  label: MessageKey
}

export const AGENT_MODES: Record<StartAgentKind, readonly AgentModeInfo[]> = {
  claude: [
    // Claude Code's default is its manual mode, which asks before an edit or
    // a command, whatever the account's own default (the server passes
    // --permission-mode manual)
    { mode: 'default', loosens: false, label: 'chat.mode.askFirst' },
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

// Which modes a start may take here: the ones that ask, or all of them when
// this client may loosen the agent's permissions (caps.agentStartLoosen);
// undefined when the server takes no mode
export type AgentModes = 'safe' | 'all'

export function agentModesOf(caps: {
  agentStartModes?: boolean
  agentStartLoosen?: boolean
}): AgentModes | undefined {
  if (!caps.agentStartModes) return undefined
  return caps.agentStartLoosen ? 'all' : 'safe'
}

// The modes of kind offered here
export function offeredModes(kind: StartAgentKind, modes: AgentModes) {
  return AGENT_MODES[kind].filter((m) => modes === 'all' || !m.loosens)
}

// The mode a start or resume takes from the saved default: default when the
// server takes none, or when it loosens and this client may not pick that
export function startModeOf(
  kind: StartAgentKind,
  saved: unknown,
  modes: AgentModes | undefined,
): string {
  if (!modes) return 'default'
  const mode = agentModeOf(kind, saved)
  return modes === 'all' || !agentModeInfo(kind, mode).loosens
    ? mode
    : 'default'
}

// A setting's resolver: a mode kind has, else default
export function resolveAgentMode<K extends StartAgentKind>(kind: K) {
  return (value: unknown) => agentModeOf(kind, value)
}

// The name of the mode a run (a job's, a schedule's, a trigger's) starts its
// agent in, as its form has it. A kind or a mode this version does not know
// keeps the server's own id, through mark, which shows its hidden characters:
// never another mode's name.
export function runModeText(
  run: { kind: string; mode?: string },
  t: Translate<MessageKey>,
  mark: (value: string) => string,
): string {
  const mode = run.mode || 'default'
  const info = Object.hasOwn(AGENT_MODES, run.kind)
    ? AGENT_MODES[run.kind as StartAgentKind].find((m) => m.mode === mode)
    : undefined
  return info ? t(info.label) : mark(mode)
}
