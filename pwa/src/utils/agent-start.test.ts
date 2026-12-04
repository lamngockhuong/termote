import { describe, expect, it } from 'vitest'
import { buildSessions, type MuxInfo } from '../hooks/use-local-sessions'
import type { MuxPane, MuxSnapshot } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  canResumeHere,
  canStartAgent,
  paneCommand,
  resumeHereAgent,
} from './agent-start'

const caps = (agentStart?: boolean): MuxSnapshot['caps'] => ({
  clientSideSelect: true,
  copyMode: false,
  agentChat: true,
  agentStart,
})

// The tab of a snapshot with these panes, the first one active, as the PWA
// builds it.
function tabOf(panes: MuxPane[], agentStart = true) {
  const snap: MuxSnapshot = {
    apiVersion: 2,
    backend: 'herdr',
    caps: caps(agentStart),
    groups: [
      {
        id: 'w1',
        name: 'work',
        tabs: [{ id: 'w1:t1', name: 'tab', active: true, panes }],
      },
    ],
  }
  const mux: MuxInfo = { backend: snap.backend, caps: snap.caps }
  return { mux, session: buildSessions(snap, {}, tFor('en')).sessions[0] }
}

const shellPane = (name: string): MuxPane => ({
  id: 'w1:p1',
  active: true,
  process: { name },
})

describe('canStartAgent', () => {
  it('offers a start on a pane that shows only its shell', () => {
    for (const shell of ['bash', 'zsh', 'pwsh.exe']) {
      const { mux, session } = tabOf([shellPane(shell)])
      expect(paneCommand(session)).toBe(shell)
      expect(canStartAgent(mux, session), shell).toBe(true)
    }
  })

  it('is hidden without caps.agentStart', () => {
    const { session } = tabOf([shellPane('bash')])
    expect(canStartAgent(tabOf([], false).mux, session)).toBe(false)
    expect(
      canStartAgent(
        { backend: 'herdr', caps: { clientSideSelect: true, copyMode: false } },
        session,
      ),
    ).toBe(false)
  })

  it('is hidden on a pane that runs an agent or something else', () => {
    const agent = tabOf([
      { ...shellPane('bash'), agent: { name: 'claude', status: 'idle' } },
    ])
    expect(canStartAgent(agent.mux, agent.session)).toBe(false)
    const vim = tabOf([shellPane('vim')])
    expect(canStartAgent(vim.mux, vim.session)).toBe(false)
    const unknown = tabOf([{ id: 'w1:p1', active: true }])
    expect(canStartAgent(unknown.mux, unknown.session)).toBe(false)
  })

  it('reads the pane the tab streams, not another one', () => {
    const { mux, session } = tabOf([
      { id: 'w1:p1', active: true, process: { name: 'vim' } },
      { id: 'w1:p2', active: false, process: { name: 'bash' } },
    ])
    expect(canStartAgent(mux, session)).toBe(false)
    expect(
      canStartAgent(mux, {
        ...session,
        paneId: 'w1:p2',
      }),
    ).toBe(true)
  })
})

describe('canResumeHere', () => {
  const withTasks = (mux: MuxInfo): MuxInfo => ({
    ...mux,
    caps: { ...mux.caps, tasks: true },
  })

  it('offers it on an idle shell where the server runs tasks', () => {
    const { mux, session } = tabOf([shellPane('bash')], false)
    expect(canResumeHere(withTasks(mux), session)).toBe(true)
    expect(canResumeHere(mux, session)).toBe(false)
  })

  it('offers it in Claude Code or Codex waiting at its prompt', () => {
    for (const name of ['claude', 'codex'] as const) {
      for (const status of ['idle', 'done']) {
        const { mux, session } = tabOf([
          { ...shellPane(name), agent: { name, status } },
        ])
        expect(canResumeHere(withTasks(mux), session)).toBe(true)
        expect(resumeHereAgent(session)).toBe(name)
        // The server cannot write to an agent's pane
        const noChat = { ...mux, caps: { ...mux.caps, agentChat: false } }
        expect(canResumeHere(withTasks(noChat), session)).toBe(false)
      }
    }
  })

  it('is hidden on a busy agent, another agent or something else', () => {
    for (const agent of [
      { name: 'claude', status: 'working' },
      { name: 'claude', status: 'blocked' },
      { name: 'codex', status: 'working' },
      { name: 'codex', status: 'blocked' },
      { name: 'opencode', status: 'idle' },
    ]) {
      const tab = tabOf([{ ...shellPane('bash'), agent }])
      expect(canResumeHere(withTasks(tab.mux), tab.session)).toBe(false)
      expect(resumeHereAgent(tab.session)).toBeUndefined()
    }
    expect(resumeHereAgent(tabOf([shellPane('bash')]).session)).toBeUndefined()
    const vim = tabOf([shellPane('vim')])
    expect(canResumeHere(withTasks(vim.mux), vim.session)).toBe(false)
    const { mux, session } = tabOf([shellPane('bash')])
    expect(
      canResumeHere(withTasks(mux), { ...session, paneId: undefined }),
    ).toBe(false)
  })
})
