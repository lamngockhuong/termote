import { act, fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { AgentRequestError, type OverviewWaiting } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'

const { mockFetchSubagents, mockInterrupt } = vi.hoisted(() => ({
  mockFetchSubagents: vi.fn(),
  mockInterrupt: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchSubagents: (id: string) => mockFetchSubagents(id),
  interruptAgent: (...a: unknown[]) => mockInterrupt(...a),
}))

import type { Session, SessionPane } from '../types/session'
import { AgentCard, statusAge } from './agent-card'

const NOW = Date.parse('2026-10-13T09:10:00Z')
const SESSION: Session = { id: 't', name: 'build', icon: '', description: '' }
const pane = (over: Partial<SessionPane> = {}): SessionPane => ({
  id: 'w1:p1',
  label: 'claude',
  hasAgent: true,
  agentName: 'claude',
  agentStatus: 'blocked',
  agentSince: '2026-10-13T09:05:00Z',
  ...over,
})

function renderCard(props: Partial<Parameters<typeof AgentCard>[0]> = {}) {
  const onOpen = vi.fn()
  const utils = render(
    <AgentCard
      session={SESSION}
      pane={pane()}
      where="api / build"
      now={NOW}
      paneKey="w1:p1"
      events={[]}
      opensChat
      onOpen={onOpen}
      {...props}
    />,
  )
  return { ...utils, onOpen }
}

describe('statusAge', () => {
  it('says how long, marked when the server first saw it so', () => {
    expect(statusAge('2026-10-13T09:05:00Z', false, NOW, tFor('en'))).toBe(
      '5 min ago',
    )
    expect(statusAge('2026-10-13T09:05:00Z', true, NOW, tFor('en'))).toBe(
      '≥ 5 min ago',
    )
    expect(statusAge('2026-10-13T09:09:50Z', true, NOW, tFor('en'))).toBe(
      'just now',
    )
    expect(statusAge(undefined, false, NOW, tFor('en'))).toBeUndefined()
    expect(statusAge('nope', false, NOW, tFor('en'))).toBeUndefined()
  })
})

describe('AgentCard', () => {
  const waitingOverview = (waiting?: OverviewWaiting) => ({
    paneId: 'w1:p1',
    key: 'w1:p1',
    waiting,
  })

  it.each<[OverviewWaiting, string]>([
    [
      { kind: 'permission', tool: 'Bash', text: 'git push' },
      'Needs approval: Bash git push',
    ],
    // A view-only device gets the tool alone
    [{ kind: 'permission', tool: 'Bash' }, 'Needs approval: Bash'],
    [{ kind: 'permission' }, 'Needs approval'],
    [{ kind: 'question', text: 'Which size?' }, 'Asks: Which size?'],
    [
      { kind: 'trust', text: '/home/user/demo' },
      'Asks to trust the folder: /home/user/demo',
    ],
    [{ kind: 'held' }, 'Holds a message from another session'],
    [{ kind: 'other', text: 'Select model' }, 'Waiting: Select model'],
    // A kind of a newer server
    [{ kind: 'later' as 'other', text: 'x' }, 'Waiting: x'],
  ])('says what a blocked agent waits for: %o', (waiting, text) => {
    const { container } = renderCard({ overview: waitingOverview(waiting) })
    expect(container.querySelector('[data-waiting]')?.textContent).toBe(text)
    // Read with the card, whose label only says it needs the user
    expect(
      screen.getByRole('button', { name: /^Open chat/ }),
    ).toHaveAccessibleDescription(expect.stringContaining(text))
  })

  it('shows the hidden characters of what the agent waits for', () => {
    const { container } = renderCard({
      overview: waitingOverview({
        kind: 'permission',
        tool: 'Bash',
        text: 'rm \u202egnp.exe',
      }),
    })
    const line = container.querySelector('[data-waiting]')
    expect(line).toHaveTextContent('Bash rm ⟨U+202E⟩gnp.exe')
    expect(line).toHaveAttribute('title', 'Bash rm ⟨U+202E⟩gnp.exe')
  })

  it('names no dialog once the agent works again', () => {
    const { container } = renderCard({
      pane: pane({ agentStatus: 'working' }),
      overview: waitingOverview({ kind: 'permission', tool: 'Bash' }),
    })
    expect(container.querySelector('[data-waiting]')).toBeNull()
  })

  it('falls back to the kind the agent reported, and keeps its message', () => {
    const reported = pane({ agentKind: 'permission', agentMessage: 'please' })
    const { container, unmount } = renderCard({
      pane: reported,
      overview: waitingOverview(),
    })
    expect(container.querySelector('[data-waiting]')).toBeNull()
    expect(screen.getByText('Needs permission')).toBeInTheDocument()
    unmount()
    renderCard({
      pane: reported,
      overview: waitingOverview({ kind: 'permission', tool: 'Bash' }),
    })
    expect(screen.getByText('Needs approval:')).toBeInTheDocument()
    expect(screen.queryByText('Needs permission')).toBeNull()
    expect(screen.getByText('please')).toBeInTheDocument()
  })

  it('shows how full the context is, ~ when the window is assumed', () => {
    const usage = {
      contextTokens: 144_000,
      contextWindow: 200_000,
      contextPercent: 72,
      model: 'claude-model',
    }
    const { rerender } = renderCard({
      overview: {
        paneId: 'w1:p1',
        key: 'w1:p1',
        usage: { ...usage, exact: true },
      },
    })
    const open = screen.getByRole('button', { name: /^Open chat/ })
    expect(open).toHaveTextContent('72%144k/200k· claude-model')
    expect(screen.getByText('72%')).toHaveClass('text-warning')
    expect(screen.getByText('72%')).not.toHaveAttribute('title')
    expect(
      screen.getByRole('meter', { hidden: true, name: 'Context' }),
    ).toHaveAttribute('aria-valuetext', '72%, 144k of 200k tokens')
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane()}
        where="build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat
        onOpen={vi.fn()}
        overview={{
          paneId: 'w1:p1',
          key: 'w1:p1',
          usage: {
            contextTokens: 190_000,
            contextWindow: 200_000,
            contextPercent: 95,
            exact: false,
          },
        }}
      />,
    )
    expect(screen.getByText('~95%')).toHaveClass('text-danger')
    expect(screen.getByText('~95%')).toHaveAttribute(
      'title',
      'Window assumed: the agent was not started with --model',
    )
    expect(open).not.toHaveTextContent('claude-model')
  })

  it('shows the hidden characters of the last words, the branch, the model and the name', () => {
    renderCard({
      pane: pane({ agentName: 'aid\u202eer' }),
      overview: {
        paneId: 'w1:p1',
        key: 'w1:p1',
        lastText: 'run \u202egnp.exe\u061c',
        branch: 'feat/\u202ex',
        changed: 1,
        usage: { contextTokens: 950, model: 'opus\u202e-1' },
      },
    })
    expect(screen.getByText('run ⟨U+202E⟩gnp.exe⟨U+061C⟩')).toBeInTheDocument()
    expect(screen.getByText(/feat\/⟨U\+202E⟩x/)).toBeInTheDocument()
    expect(screen.getByText('· opus⟨U+202E⟩-1')).toBeInTheDocument()
    expect(screen.getByText('aid⟨U+202E⟩er')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: /^Open chat: aid⟨U\+202E⟩er,/ }),
    ).toBeInTheDocument()
  })

  it("shows the session's tokens and cost once read, nothing before", () => {
    const { rerender } = renderCard({
      overview: { paneId: 'w1:p1', key: 'w1:p1' },
    })
    expect(screen.queryByTestId('session-usage')).toBeNull()
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane()}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat
        onOpen={vi.fn()}
        overview={{
          paneId: 'w1:p1',
          key: 'w1:p1',
          sessionUsage: {
            tokens: 1_200_000,
            costUsd: 3.4,
            subTokens: 300_000,
            subCostUsd: 0.8,
            pricesUpdated: '2026-11-15',
          },
        }}
      />,
    )
    expect(screen.getByTestId('session-usage')).toHaveTextContent(
      'Tokens used by this session: 1.2M tokens · ~$3.40incl. subagents 300k tokens · ~$0.80',
    )
  })

  it("shows an OpenCode session's own cost, its tokens alone at 0", () => {
    renderCard({
      pane: pane({ agentName: 'opencode', label: 'opencode' }),
      overview: {
        paneId: 'w1:p1',
        key: 'w1:p1',
        sessionUsage: { tokens: 1200, pricesUpdated: '2026-11-15' },
      },
    })
    const line = screen.getByTestId('session-usage')
    expect(line).toHaveTextContent('Tokens used by this session: 1.2k tokens')
    expect(line).not.toHaveTextContent('price')
    expect(line.title).toContain("OpenCode's cost as it recorded it")
  })

  it('shows the hidden characters of the group and tab names', () => {
    renderCard({
      where: 'a\u202epi / bu\u202eild',
      groupTitle: 'group a\u202epi',
    })
    const place = screen.getByText('a⟨U+202E⟩pi / bu⟨U+202E⟩ild')
    expect(place).toHaveAttribute('title', 'group a⟨U+202E⟩pi')
    expect(
      screen.getByRole('button', {
        name: /^Open terminal: .*, a⟨U\+202E⟩pi \/ bu⟨U\+202E⟩ild$/,
      }),
    ).toBeInTheDocument()
  })

  it('shows the status, place, last words, changes and context', () => {
    const { onOpen } = renderCard({
      worktree: true,
      groupTitle: 'workspace api',
      overview: {
        paneId: 'w1:p1',
        key: 'w1:p1',
        lastText: 'Shall I run the tests?',
        branch: 'feat/x',
        changed: 3,
        changedTruncated: true,
        usage: { contextTokens: 48_200, model: 'claude-model' },
      },
    })
    const open = screen.getByRole('button', {
      name: 'Open chat: Claude Code, Needs you, api / build',
    })
    expect(open).toHaveTextContent('Needs you · 5 min ago')
    expect(open).toHaveTextContent('worktree')
    expect(open).toHaveTextContent('feat/x· 3+ changed')
    expect(open).toHaveTextContent('48k tokens· claude-model')
    // The details are read after the name
    expect(open).toHaveAccessibleDescription(/Shall I run the tests\?/)
    expect(screen.getByTitle('workspace api')).toHaveTextContent('api / build')
    fireEvent.click(open)
    expect(onOpen).toHaveBeenLastCalledWith(
      SESSION,
      expect.objectContaining({ id: 'w1:p1' }),
      'chat',
    )
    fireEvent.click(
      screen.getByRole('button', {
        name: 'Open terminal: Claude Code, api / build',
      }),
    )
    expect(onOpen).toHaveBeenLastCalledWith(
      SESSION,
      expect.anything(),
      'terminal',
    )
  })

  it('names its figures Branch, Context and Session, each only when known', () => {
    const { rerender } = renderCard({
      overview: {
        paneId: 'w1:p1',
        key: 'w1:p1',
        branch: 'feat/x',
        changed: 2,
        usage: { contextTokens: 48_200 },
        sessionUsage: { tokens: 1200, pricesUpdated: '2026-11-15' },
      },
    })
    const open = screen.getByRole('button', { name: /^Open chat: / })
    expect(open).toHaveTextContent('Branch: feat/x· 2 changed.')
    expect(open).toHaveTextContent('Context: 48k tokens.')
    expect(open).toHaveTextContent('Session: Tokens used by this session:')
    // Read after the card's name, with the rest of its details
    expect(open).toHaveAccessibleDescription(
      /Branch:\s?feat\/x· 2 changed\.\s?Context:\s?48k tokens\.\s?Session:/,
    )
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane()}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat
        onOpen={vi.fn()}
        overview={{ paneId: 'w1:p1', key: 'w1:p1', lastText: 'hi' }}
      />,
    )
    expect(open).not.toHaveTextContent('Branch')
    expect(open).not.toHaveTextContent('Context')
    expect(open).not.toHaveTextContent('Session')
  })

  it('lights its whole first row on hover, not the open button alone', () => {
    renderCard()
    const open = screen.getByRole('button', { name: /^Open chat: / })
    // The open button spans the card, its figures included, and lights as
    // a whole; the terminal button sits over its first line, outside it
    expect(open).toHaveClass('w-full', 'hover:bg-surface-raised')
    const terminal = screen.getByRole('button', {
      name: 'Open terminal: Claude Code, api / build',
    })
    expect(open.contains(terminal)).toBe(false)
    expect(terminal.parentElement).toHaveClass('absolute')
    // On the card's surface its hover lights a step above it, not to it
    expect(terminal).toHaveClass('hover:bg-surface-raised', 'active:bg-border')
    expect(terminal).not.toHaveClass('hover:bg-surface')
  })

  it('names the job its pane works on, its hidden characters shown', () => {
    renderCard({ job: 'Fix the lo\u202egin' })
    const open = screen.getByRole('button', { name: /^Open chat: / })
    expect(open).toHaveTextContent('Job · Fix the lo⟨U+202E⟩gin')
    expect(open).toHaveAccessibleDescription(/^Job · Fix the lo⟨U\+202E⟩gin/)
  })

  it('shows a placeholder until the summary is read, none when it failed', () => {
    const { container, rerender } = renderCard({ opensChat: false })
    expect(container.querySelector('[class*="animate-pulse"]')).not.toBeNull()
    expect(
      screen.queryByRole('button', {
        name: /^Open terminal: Claude Code, api/,
      }),
    ).toBeNull()
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane()}
        where="w"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat={false}
        overviewFailed
        onOpen={() => {}}
      />,
    )
    expect(container.querySelector('[class*="animate-pulse"]')).toBeNull()
  })

  it('hides what could not be read and names an unknown agent', () => {
    renderCard({
      pane: pane({
        agentName: 'aider',
        agentStatus: undefined,
        agentSince: undefined,
      }),
      overview: {
        paneId: 'w1:p1',
        key: 'w1:p1',
        changed: 2,
        unavailable: ['changes'],
      },
    })
    const open = screen.getByRole('button', {
      name: 'Open chat: aider, status unknown, api / build',
    })
    expect(open).not.toHaveTextContent('changed')
    expect(open).not.toHaveTextContent('tokens')
  })

  it('shows the session totals as pending when their read failed', () => {
    const overview = {
      paneId: 'w1:p1',
      key: 'w1:p1',
      lastText: 'done',
      unavailable: ['sessionUsage'],
    }
    const pending = renderCard({ overview })
    expect(
      pending.container.querySelector('[class*="animate-pulse"]'),
    ).not.toBeNull()
    pending.unmount()
    // The last totals read still show, without a placeholder.
    const { container } = renderCard({
      overview: {
        ...overview,
        sessionUsage: { tokens: 1200, pricesUpdated: '2026-11-15' },
      },
    })
    expect(container.querySelector('[class*="animate-pulse"]')).toBeNull()
    expect(container).toHaveTextContent('tokens')
  })

  it('a card read without text shows no placeholder', () => {
    const { container } = renderCard({
      pane: pane({ agentName: undefined, agentSinceFirstSeen: true }),
      opensChat: false,
      overview: { paneId: 'w1:p1', key: 'w1:p1', branch: '', changed: 0 },
    })
    expect(container.querySelector('[class*="animate-pulse"]')).toBeNull()
    const open = screen.getByRole('button', { name: /^Open terminal: Agent,/ })
    expect(open).toHaveTextContent('0 changed')
    expect(screen.getByTitle(/first saw it/)).toHaveTextContent('≥ 5 min ago')
  })

  it('marks an agent that may be stuck, not by colour alone', () => {
    const { container } = renderCard({
      pane: pane({ agentStatus: 'working' }),
      stuckFor: 14,
    })
    expect(container.firstChild).toHaveAttribute('data-stuck', 'true')
    expect(
      screen.getByRole('button', { name: /^Open chat/ }),
    ).toHaveAccessibleDescription(/May be stuck: no new activity for 14 min/)
  })

  it('shows the progress the agent reports beside its state', () => {
    renderCard({ pane: pane({ agentStatus: 'working', agentProgress: 40 }) })
    expect(screen.getByText('· 40%')).toBeInTheDocument()
  })
})

describe('AgentCard history', () => {
  it('opens on the strip and, for Claude, the subagent tree', async () => {
    mockFetchSubagents.mockResolvedValue({
      nodes: [
        {
          id: 'a1',
          type: 'Explore',
          status: 'running',
          depth: 1,
          children: [],
        },
      ],
    })
    renderCard({
      events: [
        {
          seq: 1,
          ts: '2026-10-13T09:05:00Z',
          key: 'w1:p1',
          groupId: 'w1',
          tabId: 'w1:t1',
          paneId: 'w1:p1',
          agent: 'claude',
          from: '',
          to: 'blocked',
        },
      ],
    })
    const toggle = screen.getByRole('button', { name: 'History' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(mockFetchSubagents).not.toHaveBeenCalled()
    await act(async () => fireEvent.click(toggle))
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(
      screen.getByRole('img', { name: 'Last 60 min: needs you 5 min' }),
    ).toBeInTheDocument()
    expect(mockFetchSubagents).toHaveBeenCalledWith('w1:p1')
    expect(screen.getByRole('list', { name: 'Subagents' })).toBeInTheDocument()
    // No row to open unless the overview offers it
    expect(
      screen.queryByRole('button', { name: /^Open the conversation/ }),
    ).toBeNull()
    // Closed again, it still counts the subagents it read.
    await act(async () => fireEvent.click(toggle))
    expect(
      screen.getByRole('button', { name: 'History · 1 subagent, 1 running' }),
    ).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('list', { name: 'Subagents' })).toBeNull()
  })

  it("opens a subagent's conversation through the overview", async () => {
    const sub = {
      id: 'a1',
      type: 'Explore',
      status: 'done',
      depth: 1,
      children: [],
    }
    mockFetchSubagents.mockResolvedValue({ nodes: [sub] })
    const onOpenSubagent = vi.fn()
    // A pane of its own: the tree read for w1:p1 stays counted
    renderCard({ pane: pane({ id: 'w1:p7' }), onOpenSubagent })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'History' })),
    )
    fireEvent.click(
      screen.getByRole('button', { name: 'Open the conversation of Explore' }),
    )
    expect(onOpenSubagent).toHaveBeenCalledWith(sub)
  })

  it("reads an OpenCode session's subagent tree", async () => {
    mockFetchSubagents.mockClear()
    mockFetchSubagents.mockResolvedValue({ nodes: [] })
    renderCard({ pane: pane({ id: 'w1:p8', agentName: 'opencode' }) })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'History' })),
    )
    expect(mockFetchSubagents).toHaveBeenCalledWith('w1:p8')
  })

  it('has no subagent tree for another agent', async () => {
    mockFetchSubagents.mockClear()
    renderCard({ pane: pane({ id: 'w1:p9', agentName: 'codex' }) })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'History' })),
    )
    expect(mockFetchSubagents).not.toHaveBeenCalled()
    expect(screen.queryByRole('list', { name: 'Subagents' })).toBeNull()
    expect(screen.getByText('No data yet')).toBeInTheDocument()
  })
})

describe('AgentCard Stop', () => {
  const ov = { paneId: 'w1:p1', key: 'w1:p1', cursor: 'c1' }
  const stop = () =>
    screen.queryByRole('button', { name: 'Stop Claude Code, api / build' })

  it("shows for a working agent it may stop, with the card's cursor", async () => {
    mockInterrupt.mockResolvedValueOnce(undefined)
    const working = pane({ agentStatus: 'working' })
    const { rerender } = renderCard({
      pane: working,
      overview: ov,
      canStop: true,
    })
    // The card's buttons in Tab order: open, Stop, terminal, History
    const order = screen
      .getAllByRole('button')
      .map((b) => b.getAttribute('aria-label'))
    expect(order).toEqual([
      expect.stringMatching(/^Open chat: /),
      'Stop Claude Code, api / build',
      'Open terminal: Claude Code, api / build',
      null,
    ])
    expect(screen.getAllByRole('button')[3]).toHaveTextContent('History')
    await act(async () => {
      fireEvent.click(stop() as HTMLElement)
    })
    expect(mockInterrupt).toHaveBeenCalledWith('w1:p1', 'c1')
    expect(
      screen.getByRole('button', { name: 'Stopping Claude Code…' }),
    ).toBeDisabled()
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane({ agentStatus: 'idle', agentSince: '2026-10-13T09:09:00Z' })}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat={false}
        onOpen={vi.fn()}
        overview={ov}
        canStop
      />,
    )
    expect(stop()).toBeNull()
  })

  it('none while only background work is left, with a row saying so', async () => {
    const working = pane({ agentStatus: 'working' })
    const { rerender } = renderCard({
      pane: working,
      overview: { ...ov, background: '1 background agent' },
      canStop: true,
    })
    expect(stop()).toBeNull()
    expect(
      screen.getByText('Turn done · 1 background agent still running'),
    ).toBeInTheDocument()
    // Not working: neither the row nor the button.
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane({ agentStatus: 'idle' })}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat={false}
        onOpen={vi.fn()}
        overview={{ ...ov, background: '1 background agent' }}
        canStop
      />,
    )
    expect(screen.queryByText(/still running/)).toBeNull()
    // Stopping when the turn ended: the button stays until the status moves.
    mockInterrupt.mockResolvedValueOnce(undefined)
    rerender(
      <AgentCard
        session={SESSION}
        pane={working}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat={false}
        onOpen={vi.fn()}
        overview={ov}
        canStop
      />,
    )
    await act(async () => {
      fireEvent.click(stop() as HTMLElement)
    })
    rerender(
      <AgentCard
        session={SESSION}
        pane={working}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat={false}
        onOpen={vi.fn()}
        overview={{ ...ov, background: '1 shell' }}
        canStop
      />,
    )
    expect(
      screen.getByRole('button', { name: 'Stopping Claude Code…' }),
    ).toBeDisabled()
  })

  it('none when not allowed, not working, or without a cursor', () => {
    const working = pane({ agentStatus: 'working' })
    const { rerender } = renderCard({ pane: working, overview: ov })
    expect(stop()).toBeNull()
    rerender(
      <AgentCard
        session={SESSION}
        pane={pane({ agentStatus: 'idle' })}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat
        onOpen={vi.fn()}
        overview={ov}
        canStop
      />,
    )
    expect(stop()).toBeNull()
    rerender(
      <AgentCard
        session={SESSION}
        pane={working}
        where="api / build"
        now={NOW}
        paneKey="w1:p1"
        events={[]}
        opensChat
        onOpen={vi.fn()}
        overview={{ paneId: 'w1:p1', key: 'w1:p1' }}
        canStop
      />,
    )
    expect(stop()).toBeNull()
  })

  it('says why it was not stopped, to the overview', async () => {
    const working = pane({ agentStatus: 'working' })
    mockInterrupt.mockRejectedValueOnce(
      new AgentRequestError(409, 'agent_blocked', 'no'),
    )
    const onStopFailed = vi.fn()
    const { unmount } = renderCard({
      pane: working,
      overview: ov,
      canStop: true,
      opensChat: false,
      onStopFailed,
    })
    expect(stop()).toBeInTheDocument()
    expect(
      screen.queryByRole('button', {
        name: 'Open terminal: Claude Code, api / build',
      }),
    ).toBeNull()
    await act(async () => {
      fireEvent.click(stop() as HTMLElement)
    })
    expect(onStopFailed).toHaveBeenCalledWith(
      'Claude Code was not stopped: The agent waits for an answer to a dialog',
    )
    expect(stop()).not.toBeDisabled()
    unmount()
    mockInterrupt.mockRejectedValueOnce(new TypeError('offline'))
    renderCard({ pane: working, overview: ov, canStop: true, onStopFailed })
    await act(async () => {
      fireEvent.click(stop() as HTMLElement)
    })
    expect(onStopFailed).toHaveBeenLastCalledWith(
      expect.stringMatching(/^Claude Code was not stopped: /),
    )
    // Without anyone to tell, a refusal is dropped.
    mockInterrupt.mockRejectedValueOnce(new TypeError('offline'))
    renderCard({ pane: working, overview: ov, canStop: true })
    await act(async () => {
      fireEvent.click(
        screen.getAllByRole('button', {
          name: 'Stop Claude Code, api / build',
        })[1],
      )
    })
    expect(onStopFailed).toHaveBeenCalledTimes(2)
  })
})
