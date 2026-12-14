import { describe, expect, it } from 'vitest'
import { AGENT_MODES, agentModeInfo, agentModeOf } from './agent-modes'

describe('agent modes', () => {
  // The server's table (server/agent_start_mode.go): the same names, and
  // the same ones that loosen
  it('names the modes the server takes', () => {
    const table = Object.fromEntries(
      Object.entries(AGENT_MODES).map(([k, ms]) => [
        k,
        ms.map((m) => (m.loosens ? `${m.mode}!` : m.mode)),
      ]),
    )
    expect(table).toEqual({
      claude: ['default', 'plan', 'acceptEdits!', 'auto!', 'bypass!'],
      codex: ['default', 'read-only', 'workspace-write!', 'bypass!'],
      opencode: ['default', 'auto!'],
    })
  })

  it('keeps only a mode the agent has', () => {
    expect(agentModeOf('claude', 'plan')).toBe('plan')
    expect(agentModeOf('codex', 'plan')).toBe('default')
    expect(agentModeOf('opencode', 7)).toBe('default')
    expect(agentModeInfo('codex', 'nope').mode).toBe('default')
    expect(agentModeInfo('opencode', 'auto').loosens).toBe(true)
  })
})
