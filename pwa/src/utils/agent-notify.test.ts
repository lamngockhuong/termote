import { describe, expect, it } from 'vitest'
import fixtureJson from '../../../server/testdata/agent-transitions.json?raw'
import { tFor } from '../i18n/i18n-context'
import { type Session, toAgentStatus } from '../types/session'
import {
  type AgentEvent,
  agentTransitions,
  alertRoute,
  cleanName,
  doneAllowed,
  type NotifyContext,
  notificationContent,
  type PaneStatusEntry,
} from './agent-notify'
import { remapEntries } from './pane-remap'

type Since = Record<string, { at: string; firstSeen: boolean }>

interface Fixture {
  cases: {
    name: string
    steps: Record<string, string | null>[]
    since?: Since[]
    events: { paneId: string; kind: string; worked?: number | null }[][]
  }[]
  doneAllowed: { mode: string; worked: number | null; allowed: boolean }[]
}

// One tab per pane, as the server's snapshot would list them; "unknown" and
// null arrive as an agent with no status, as from the snapshot; "none" is a
// pane with no agent.
function sessionsOf(
  step: Record<string, string | null>,
  since: Since = {},
): Session[] {
  return Object.entries(step).map(([paneId, status]) => ({
    id: `t-${paneId}`,
    name: paneId,
    icon: '',
    description: '',
    groupId: 'g',
    panes: [
      {
        id: paneId,
        label: paneId,
        hasAgent: status !== 'none',
        agentName: status === 'none' ? undefined : 'claude',
        agentStatus: toAgentStatus(status ?? undefined),
        agentSince: since[paneId]?.at,
        agentSinceFirstSeen: since[paneId]?.firstSeen,
      },
    ],
  }))
}

describe('agentTransitions (shared fixture)', () => {
  const fixture: Fixture = JSON.parse(fixtureJson)
  it.each(fixture.cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
    let prev = new Map<string, PaneStatusEntry>()
    c.steps.forEach((step, i) => {
      const { next, events } = agentTransitions(
        prev,
        sessionsOf(step, c.since?.[i]),
        // The server's watcher reads every 5 s
        i * 5000,
      )
      const got = events
        .map((e) => ({
          paneId: e.paneId,
          kind: e.kind,
          ...(e.kind === 'done' && { worked: e.worked }),
        }))
        .sort((a, b) => a.paneId.localeCompare(b.paneId))
      expect(got, `step ${i}`).toEqual(c.events[i])
      prev = next
    })
  })

  it.each(
    fixture.doneAllowed.map((d) => [d.mode, d.worked, d.allowed] as const),
  )('doneAllowed(%j, %j) is %j', (mode, worked, allowed) => {
    expect(doneAllowed(mode, worked)).toBe(allowed)
  })

  it('waits before it tells of a new dialog, also when read again at once', () => {
    const at = (s: string) => ({
      p1: { at: `2026-11-30T10:00:${s}.000Z`, firstSeen: false },
    })
    let prev = new Map<string, PaneStatusEntry>()
    const read = (since: string, now: number) => {
      const r = agentTransitions(
        prev,
        sessionsOf({ p1: 'blocked' }, at(since)),
        now,
      )
      prev = r.next
      return r.events.map((e) => e.kind)
    }
    expect(read('05', 0)).toEqual([])
    expect(read('08', 5000)).toEqual([])
    expect(read('08', 5000)).toEqual([])
    expect(read('08', 5250)).toEqual([])
    expect(read('08', 6000)).toEqual(['blocked'])
    expect(read('08', 9000)).toEqual([])
  })

  it("keeps a pane's since with its status through a remap", () => {
    const at = (s: string) => `2026-11-30T10:${s}.000Z`
    const pane = (id: string, status: 'working' | 'done', since: string) => ({
      id: `t-${id}`,
      name: id,
      icon: '',
      description: '',
      groupId: 'g',
      panes: [
        {
          id,
          label: id,
          hasAgent: true,
          agentStatus: status,
          agentSince: since,
        },
      ],
    })
    const { next } = agentTransitions(new Map(), [
      pane('p1', 'working', at('00:00')),
    ])
    // A window move gives the pane the id p2
    remapEntries(next, {
      moved: new Map([['p1', 'p2']]),
      stale: new Set(['p1', 'p2']),
    })
    const { events } = agentTransitions(next, [pane('p2', 'done', at('01:30'))])
    expect(events).toEqual([
      expect.objectContaining({ paneId: 'p2', kind: 'done', worked: 90_000 }),
    ])
  })

  it('describes the event with its tab, group and agent', () => {
    const prev = new Map<string, PaneStatusEntry>([
      ['p1', { status: 'working' }],
    ])
    const { events } = agentTransitions(prev, [
      {
        id: 't1',
        name: 'tab',
        icon: '',
        description: '',
        groupId: 'g1',
        panes: [
          {
            id: 'p1',
            label: '',
            hasAgent: true,
            agentName: 'codex',
            agentStatus: 'blocked',
          },
        ],
      },
      // A tab without panes (the first-load fallback) is skipped.
      { id: '0', name: 'shell', icon: '', description: '' },
    ])
    expect(events).toEqual([
      {
        kind: 'blocked',
        groupId: 'g1',
        tabId: 't1',
        paneId: 'p1',
        agentName: 'codex',
      },
    ])
  })
})

describe('alertRoute', () => {
  const event: AgentEvent = { kind: 'blocked', tabId: 't', paneId: 'p1' }
  const ctx: NotifyContext = {
    enabled: true,
    permission: 'granted',
    pushActive: false,
    inApp: true,
    visible: true,
    focused: true,
    activePaneId: 'p2',
  }

  it('shows the banner for another pane while the page is on screen', () => {
    expect(alertRoute(event, ctx)).toBe('banner')
    // Without notifications or their permission too: the banner needs none
    expect(
      alertRoute(event, {
        ...ctx,
        enabled: false,
        permission: 'unsupported',
      }),
    ).toBe('banner')
    // Turned off: nothing while the user looks at the app
    expect(alertRoute(event, { ...ctx, inApp: false })).toBeNull()
  })

  it('notifies while the page is not on screen', () => {
    for (const away of [{ visible: false }, { focused: false }]) {
      expect(alertRoute(event, { ...ctx, ...away })).toBe('system')
      // The pane on screen too, once the user looks away
      expect(alertRoute(event, { ...ctx, ...away, activePaneId: 'p1' })).toBe(
        'system',
      )
      expect(alertRoute(event, { ...ctx, ...away, enabled: false })).toBeNull()
      for (const permission of ['default', 'denied', 'unsupported'] as const)
        expect(alertRoute(event, { ...ctx, ...away, permission })).toBeNull()
    }
  })

  it('never alerts for the pane on screen', () => {
    expect(alertRoute(event, { ...ctx, activePaneId: 'p1' })).toBeNull()
  })

  it('leaves everything to the service worker with push', () => {
    expect(alertRoute(event, { ...ctx, pushActive: true })).toBeNull()
    expect(
      alertRoute(event, { ...ctx, pushActive: true, visible: false }),
    ).toBeNull()
  })
})

describe('cleanName', () => {
  it('strips control and bidi characters, trims and truncates', () => {
    expect(cleanName(' a\u0007b\u009bc‮d⁦e‏f ')).toBe('abcdef')
    expect(cleanName('x'.repeat(80))).toHaveLength(64)
    // Characters, not UTF-16 units: an emoji is never cut in half.
    expect(cleanName('😀'.repeat(70))).toBe('😀'.repeat(64))
    expect(cleanName(undefined)).toBe('')
  })

  it('strips zero-width spaces, which could also disguise a name', () => {
    expect(cleanName('a\u200bdm\u2060i\ufeffn')).toBe('admin')
    // A joined emoji stays one
    expect(cleanName('dev 👩\u200d💻')).toBe('dev 👩\u200d💻')
  })
})

describe('notificationContent', () => {
  const sessions: Session[] = [
    { id: '$1:2', name: 'build‮', icon: '', description: '' },
  ]
  const groups = [{ id: '$1', name: 'work' }]

  it('names the agent, group and tab and links to the pane', () => {
    const c = notificationContent(
      {
        kind: 'blocked',
        groupId: '$1',
        tabId: '$1:2',
        paneId: '%3',
        agentName: 'claude',
      },
      sessions,
      groups,
      tFor('en'),
    )
    expect(c).toEqual({
      title: 'Agent needs you',
      options: {
        body: 'claude · work / build',
        tag: '%3',
        renotify: true,
        icon: '/pwa-192x192.png',
        badge: '/badge-96x96.png',
        data: { hash: '#/s/%241/%241%3A2/%253' },
      },
    })
  })

  it("leaves a hidden workspace's name out", () => {
    const event = {
      kind: 'blocked' as const,
      groupId: '$1',
      tabId: '$1:2',
      paneId: '%3',
      agentName: 'claude',
    }
    const hidden = notificationContent(
      event,
      sessions,
      groups,
      tFor('en'),
      new Set(['$1']),
    )
    expect(hidden.options.body).toBe('claude · build')
    // The link still opens the pane
    expect(hidden.options.data.hash).toBe('#/s/%241/%241%3A2/%253')
    const other = notificationContent(
      event,
      sessions,
      groups,
      tFor('en'),
      new Set(['$2']),
    )
    expect(other.options.body).toBe('claude · work / build')
  })

  it('names the pane by the name the user gave it, before the agent', () => {
    const named = (paneId: string, name: string) =>
      notificationContent(
        {
          kind: 'blocked',
          groupId: '$1',
          tabId: '$1:2',
          paneId,
          agentName: 'claude',
        },
        [
          {
            ...sessions[0],
            panes: [
              { id: '%3', label: 'api', name, hasAgent: true },
              { id: '%4', label: 'claude', hasAgent: true },
            ],
          },
        ],
        groups,
        tFor('en'),
      ).options.body
    expect(named('%3', 'api\u202e')).toBe('api · work / build')
    expect(named('%3', 'tests')).toBe('tests · work / build')
    // A pane without a name keeps the agent's
    expect(named('%4', 'x')).toBe('claude · work / build')
  })

  describe('a tab nobody named', () => {
    const event = {
      kind: 'done' as const,
      groupId: '$1',
      tabId: '$1:2',
      paneId: '%3',
      agentName: 'claude',
    }
    const body = (autoName: string | undefined, hidden: string[] = []) =>
      notificationContent(
        event,
        [{ ...sessions[0], name: '6', autoName }],
        groups,
        tFor('en'),
        new Set(hidden),
      ).options.body

    it("goes by its agent's conversation title, cleaned", () => {
      expect(body('Fix the\u202e login bug')).toBe(
        'claude · work / Fix the login bug',
      )
      expect(body(undefined)).toBe('claude · work / 6')
    })

    it('keeps its own name when nothing of the title is left once cleaned', () => {
      expect(body('\u202e \u2066')).toBe('claude · work / 6')
    })

    it('never shows the title of a hidden workspace', () => {
      expect(body('Fix the login bug', ['$1'])).toBe('claude · 6')
      expect(body('Fix the login bug', ['$2'])).toBe(
        'claude · work / Fix the login bug',
      )
    })
  })

  it('falls back to generic text without names or a group', () => {
    const c = notificationContent(
      { kind: 'done', tabId: 'gone', paneId: 'p' },
      sessions,
      groups,
      tFor('en'),
    )
    expect(c.title).toBe('Agent finished')
    expect(c.options.body).toBe('Agent')
    expect(c.options.data.hash).toBe('')
  })
})
