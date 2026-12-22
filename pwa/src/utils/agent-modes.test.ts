import { describe, expect, it } from 'vitest'
import {
  AGENT_MODES,
  agentModeInfo,
  agentModeOf,
  agentModesOf,
  offeredModes,
  resolveAgentMode,
  startModeOf,
} from './agent-modes'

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

  // Claude Code's default is its manual mode (--permission-mode manual):
  // it asks first, whatever the account's default; the others' default is
  // their own configuration's
  it("names Claude Code's default Ask first, the others' Default", () => {
    expect(agentModeInfo('claude', 'default').label).toBe('chat.mode.askFirst')
    expect(agentModeInfo('codex', 'default').label).toBe('chat.mode.default')
    expect(agentModeInfo('opencode', 'default').label).toBe('chat.mode.default')
  })

  it('keeps only a mode the agent has', () => {
    expect(agentModeOf('claude', 'plan')).toBe('plan')
    expect(agentModeOf('codex', 'plan')).toBe('default')
    expect(agentModeOf('opencode', 7)).toBe('default')
    expect(agentModeInfo('codex', 'nope').mode).toBe('default')
    expect(agentModeInfo('opencode', 'auto').loosens).toBe(true)
  })

  it('offers the modes that loosen only where this client may pick them', () => {
    expect(agentModesOf({})).toBeUndefined()
    expect(agentModesOf({ agentStartModes: true })).toBe('safe')
    expect(
      agentModesOf({ agentStartModes: true, agentStartLoosen: true }),
    ).toBe('all')
    expect(offeredModes('codex', 'safe').map((m) => m.mode)).toEqual([
      'default',
      'read-only',
    ])
    expect(offeredModes('opencode', 'all')).toHaveLength(2)
    expect(startModeOf('claude', 'plan', undefined)).toBe('default')
    expect(startModeOf('claude', 'bypass', 'safe')).toBe('default')
    expect(startModeOf('claude', 'plan', 'safe')).toBe('plan')
    expect(startModeOf('claude', 'bypass', 'all')).toBe('bypass')
    expect(resolveAgentMode('codex')('nope')).toBe('default')
    expect(resolveAgentMode('codex')('read-only')).toBe('read-only')
  })
})
