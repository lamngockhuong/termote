import { type ClaudeHookState, MUX_API_VERSION } from '../hooks/use-mux-api'
import { APP_INFO } from '../utils/app-info'
import { ACME_SUBAGENT, ACME_SUBAGENT_TRANSCRIPT } from './fixtures/agent'
import { demoGate, demoGateSlots, demoHostStats } from './fixtures/system'
import { DEMO_CAPS, DEMO_HOME } from './fixtures/workspace'
import { fail, type Handler, json, unsupported } from './http'
import { gitStatus } from './repo'
import { lastAssistantText } from './routes-agent'
import { lanRef } from './routes-lan'
import { plainScreen } from './screens'
import {
  type DemoState,
  findPane,
  findTab,
  iso,
  layOut,
  newMuxId,
  paneRoot,
  REPO_ROOT,
} from './state'

// The routes of the machine itself: what runs where (groups, tabs, panes),
// its health and activity, as the Herdr backend answers them.

const ok = () => json({ ok: true })
const unknownPane = () => fail(404, 'unknown_pane', 'unknown pane')
const unknownTab = () => fail(404, 'unknown_tab', 'unknown tab')
const unknownGroup = () => fail(404, 'unknown_group', 'unknown group')

// Moves list's item at from to index (clamped)
function move<T>(list: T[], from: number, index: number) {
  const [item] = list.splice(from, 1)
  list.splice(Math.max(0, Math.min(index, list.length)), 0, item)
}

// The Herdr the demo stands for
const DEMO_HERDR_VERSION = '0.9.5'

const health: Handler = () =>
  json({
    apiVersion: MUX_API_VERSION,
    backend: 'herdr',
    status: 'ok',
    version: APP_INFO.version,
    install: 'release',
  })

const snapshot: Handler = ({ state }) =>
  json({
    apiVersion: MUX_API_VERSION,
    backend: 'herdr',
    caps: DEMO_CAPS,
    groups: structuredClone(state.groups),
    serverNow: iso(state),
    instanceId: 'demo',
    lanNetwork: lanRef(state),
  })

const activity: Handler = ({ state, query }) => {
  const after = Number(query.get('after') ?? 0)
  return json({
    events: state.activity.filter((e) => e.seq > after),
    latest: state.activity.length,
    oldest: 1,
    serverNow: iso(state),
  })
}

const overview: Handler = ({ state, query }) => {
  const only = query.get('pane')
  const changed = gitStatus(state).length
  const panes = []
  for (const g of state.groups)
    for (const tab of g.tabs)
      for (const p of tab.panes) {
        if (!p.agent || (only && p.id !== only)) continue
        const last = lastAssistantText(state, p.id)
        const inRepo = paneRoot({ group: g, tab, pane: p }) === REPO_ROOT
        panes.push({
          paneId: p.id,
          key: p.id,
          lastText: last?.text,
          lastTs: last?.ts,
          // The dialog of fixtures/agent.ts (REPLY_PROMPT)
          ...(state.turns.get(p.id)?.stage === 'asking'
            ? {
                waiting: {
                  kind: 'permission',
                  tool: 'Bash',
                  text: 'go test ./auth/...',
                },
              }
            : {}),
          ...(inRepo ? { branch: 'main' } : {}),
          ...(inRepo && !only ? { changed } : {}),
          usage: {
            contextTokens: inRepo ? 52_400 : 18_900,
            model: 'claude-sonnet-4-5',
            contextWindow: 200_000,
            contextPercent: inRepo ? 26 : 9,
            exact: true,
          },
          sessionUsage: inRepo
            ? {
                tokens: 1_240_000,
                costUsd: 1.62,
                subTokens: 310_000,
                subCostUsd: 0.41,
                pricesUpdated: DEMO_PRICES_UPDATED,
              }
            : {
                tokens: 280_000,
                costUsd: 0.37,
                pricesUpdated: DEMO_PRICES_UPDATED,
              },
        })
      }
  return json({ serverNow: iso(state), panes, accounts: demoAccounts(state) })
}

// The plan limits the demo shows: a Claude account as its status line
// reports it and a Codex one as its transcript recorded it (made up)
function demoAccounts(state: DemoState) {
  const now = state.now()
  const at = (ms: number) => new Date(now + ms).toISOString()
  return [
    {
      key: 'demo-claude',
      agent: 'claude',
      plan: 'max',
      state: 'ok',
      source: 'statusline',
      updatedAt: at(-60_000),
      windows: [
        {
          usedPercent: 17,
          windowMinutes: 300,
          kind: 'session',
          resetsAt: at(3 * 3600_000),
        },
        {
          usedPercent: 42,
          windowMinutes: 10080,
          kind: 'weekly',
          resetsAt: at(4 * 86_400_000),
        },
        {
          usedPercent: 63,
          windowMinutes: 10080,
          kind: 'weekly',
          model: 'Opus',
          resetsAt: at(4 * 86_400_000),
        },
      ],
    },
    {
      key: 'demo-codex',
      agent: 'codex',
      plan: 'plus',
      source: 'transcript',
      updatedAt: at(-5 * 60_000),
      windows: [
        { usedPercent: 12, windowMinutes: 300, resetsAt: at(2 * 3600_000) },
        { usedPercent: 33, windowMinutes: 10080, resetsAt: at(5 * 86_400_000) },
      ],
    },
  ]
}

// The demo's plan limits: the status line reports, reading the sign-ins
// is off and turns on for show, nothing is ever read
let demoConsent = false
// Settings > Claude Code questions: whether the demo's hook is on
let demoClaudeHook = false

const claudeHookState = (): ClaudeHookState => ({
  available: true,
  full: true,
  enabled: demoClaudeHook,
  dirs: [{ key: 'demo-claude', agent: 'claude', name: `${DEMO_HOME}/.claude` }],
  pendingDirs: [],
})
const planLimits = () =>
  json({
    os: 'linux',
    full: true,
    consent: {
      available: true,
      enabled: demoConsent,
      pendingDirs: [],
      dirs: [
        { key: 'demo-claude', agent: 'claude', name: `${DEMO_HOME}/.claude` },
        { key: 'demo-codex', agent: 'codex', name: `${DEMO_HOME}/.codex` },
      ],
    },
    places: [
      {
        agent: 'claude',
        where: `${DEMO_HOME}/.claude/.credentials.json`,
        fields: 'claudeAiOauth.accessToken, expiresAt, subscriptionType',
      },
      {
        agent: 'claude',
        where: `${DEMO_HOME}/.claude.json`,
        fields: 'oauthAccount.emailAddress',
      },
      {
        agent: 'codex',
        where: `${DEMO_HOME}/.codex/auth.json`,
        fields:
          'tokens.access_token, tokens.account_id, tokens.id_token (email, plan)',
      },
    ],
    statusline: {
      available: true,
      installed: [
        { key: 'demo-claude', agent: 'claude', name: `${DEMO_HOME}/.claude` },
      ],
    },
  })

// The demo's price table date and token usage: today's 15 minutes and two
// earlier days', every session of the machine (or of a pane's folder)
const DEMO_PRICES_UPDATED = '2026-11-15'
const usageSummary: Handler = ({ state }) => {
  const bucket = (daysAgo: number) =>
    new Date(
      Math.floor((Date.parse(iso(state)) - daysAgo * 86_400_000) / 900_000) *
        900_000,
    ).toISOString()
  return json({
    buckets: [
      { t: bucket(3), agent: 'claude', tokens: 4_100_000, costUsd: 5.35 },
      { t: bucket(1), agent: 'codex', tokens: 900_000, costUsd: 0.64 },
      { t: bucket(0), agent: 'claude', tokens: 1_520_000, costUsd: 1.99 },
    ],
    since: bucket(8),
    truncated: false,
    pricesUpdated: DEMO_PRICES_UPDATED,
  })
}

const selectTab: Handler = ({ state, params }) => {
  const found = findTab(state, params.id)
  if (!found) return unknownTab()
  for (const t of found.group.tabs) t.active = t === found.tab
  return ok()
}

const createTab: Handler = ({ state, body }) => {
  const group =
    state.groups.find((g) => g.id === body?.groupId) ?? state.groups[0]
  if (!group) return unknownGroup()
  const root = group.tabs[0]?.panes[0]?.process?.cwd ?? DEMO_HOME
  const tabId = newMuxId(state, group, 't')
  const paneId = newMuxId(state, group, 'p')
  const tab = {
    id: tabId,
    key: tabId,
    name: body?.name || String(group.tabs.length + 1),
    active: true,
    panes: [{ id: paneId, active: true, process: { name: 'bash', cwd: root } }],
  }
  layOut(tab)
  for (const t of group.tabs) t.active = false
  group.tabs.push(tab)
  return json({ ok: true, id: tabId })
}

const changeTab: Handler = ({ state, params, method, body }) => {
  const found = findTab(state, params.id)
  if (!found) return unknownTab()
  if (method === 'PATCH') {
    found.tab.name = String(body?.name ?? '')
    return ok()
  }
  const { group, tab } = found
  group.tabs.splice(group.tabs.indexOf(tab), 1)
  if (tab.active && group.tabs[0]) group.tabs[0].active = true
  if (group.tabs.length === 0)
    state.groups.splice(state.groups.indexOf(group), 1)
  return ok()
}

const moveTab: Handler = ({ state, params, body }) => {
  const found = findTab(state, params.id)
  if (!found) return unknownTab()
  const tabs = found.group.tabs
  move(tabs, tabs.indexOf(found.tab), Number(body?.index))
  return json({ id: found.tab.id })
}

const createGroup: Handler = ({ state, body }) => {
  const name = String(body?.name ?? '').trim()
  if (!name) return fail(400, 'invalid_name', 'invalid name')
  const cwd = String(body?.cwd ?? '').trim()
  const root = cwd ? cwd.replace(/^~(?=\/|$)/, DEMO_HOME) : DEMO_HOME
  const id = newMuxId(state, null, 'w')
  const tab = {
    id: `${id}:t1`,
    key: `${id}:t1`,
    name: '1',
    active: true,
    panes: [
      { id: `${id}:p1`, active: true, process: { name: 'bash', cwd: root } },
    ],
  }
  layOut(tab)
  state.groups.push({ id, name, tabs: [tab] })
  if (cwd) {
    state.recentGroups = state.recentGroups.filter((r) => r.cwd !== cwd)
    state.recentGroups.unshift({ id: `r${id}`, name, cwd })
  }
  return json({ id })
}

const changeGroup: Handler = ({ state, params, method, body }) => {
  const group = state.groups.find((g) => g.id === params.id)
  if (!group) return unknownGroup()
  if (method === 'PATCH') {
    const name = String(body?.name ?? '').trim()
    if (!name) return fail(400, 'invalid_name', 'invalid name')
    group.name = name
  } else state.groups.splice(state.groups.indexOf(group), 1)
  return json({})
}

const moveGroup: Handler = ({ state, params, body }) => {
  const from = state.groups.findIndex((g) => g.id === params.id)
  if (from < 0) return unknownGroup()
  move(state.groups, from, Number(body?.index))
  return json({})
}

const recentGroups: Handler = ({ state }) =>
  json({ groups: state.recentGroups, readOnly: false })

const removeRecent: Handler = ({ state, params }) => {
  const before = state.recentGroups.length
  state.recentGroups = state.recentGroups.filter((r) => r.id !== params.id)
  if (state.recentGroups.length === before)
    return fail(404, 'unknown_recent', 'unknown recent group')
  return json({})
}

const changePane: Handler = ({ state, params, method, body }) => {
  const ref = findPane(state, params.id)
  if (!ref) return unknownPane()
  if (method === 'PATCH') {
    const name = String(body?.name ?? '').trim()
    if (name.length > 64) return fail(400, 'invalid_name', 'invalid name')
    if (name) ref.pane.name = name
    else delete ref.pane.name
    return json({})
  }
  const { tab, pane } = ref
  tab.panes.splice(tab.panes.indexOf(pane), 1)
  if (tab.panes.length === 0) {
    ref.group.tabs.splice(ref.group.tabs.indexOf(tab), 1)
    if (ref.group.tabs.length === 0)
      state.groups.splice(state.groups.indexOf(ref.group), 1)
  } else {
    if (pane.active) tab.panes[0].active = true
    layOut(tab)
  }
  return ok()
}

const splitPane: Handler = ({ state, params, body }) => {
  const ref = findPane(state, params.id)
  if (!ref) return unknownPane()
  const id = newMuxId(state, ref.group, 'p')
  const { tab } = ref
  tab.panes.splice(tab.panes.indexOf(ref.pane) + 1, 0, {
    id,
    active: false,
    process: { name: 'bash', cwd: paneRoot(ref) },
  })
  layOut(tab, body?.direction === 'down' ? 'down' : 'right')
  return json({ id })
}

// Zoom, swap and resize change only the desktop's layout (caps.paneStream):
// the PWA does not offer them, and the demo has no desktop
const paneOk: Handler = ({ state, params }) =>
  findPane(state, params.id) ? json({}) : unknownPane()

const paneWrite: Handler = ({ state, params }) =>
  findPane(state, params.id) ? ok() : unknownPane()

const paneText: Handler = ({ state, params }) => {
  if (!findPane(state, params.id)) return unknownPane()
  const text = plainScreen(state, params.id)
  return json({
    text,
    lines: text.split('\n').length,
    truncated: false,
    more: false,
  })
}

// Only the acme-api agent has a subagent, done
const subagents: Handler = ({ params }) =>
  json({ nodes: params.id === 'w1:p1' ? [ACME_SUBAGENT] : [] })

const subagentTranscript: Handler = ({ params }) =>
  params.id === 'w1:p1' && params.agentId === ACME_SUBAGENT.id
    ? json({
        agent: 'claude',
        sessionId: 'demo',
        status: 'unknown',
        entries: ACME_SUBAGENT_TRANSCRIPT,
        cursor: 'demo-sub',
        reset: true,
      })
    : fail(404, 'session_not_found', 'no such session')

const worktrees: Handler = ({ state, query }) => {
  const group = state.groups.find((g) => g.id === query.get('groupId'))
  if (!group) return unknownGroup()
  return json({
    repoName: 'acme-api',
    worktrees: [
      {
        path: REPO_ROOT,
        branch: 'main',
        linked: false,
        openable: false,
        groupId: 'w1',
      },
    ],
    branches: ['main'],
  })
}

export const MUX_ROUTES: Record<string, Handler> = {
  'GET /health': health,
  'GET /snapshot': snapshot,
  'GET /activity': activity,
  'GET /overview': overview,
  'GET /usage': usageSummary,
  'GET /panes/{id}/agent/usage/summary': usageSummary,
  'GET /system': ({ state }) => json(demoHostStats(state.now())),
  'GET /gate': ({ state }) => json(demoGate(state.now())),
  'GET /gate/slots': () => json(demoGateSlots()),
  // The demo reaches no other machine
  'GET /machines': () => json({ machines: [] }),
  'POST /machines/retry': () =>
    json({ error: 'no such machine', code: 'machine_unknown' }, 404),
  // No agent proposes settings in the demo (its snapshot never names one)
  'GET /settings/proposal': () =>
    json({ error: 'no settings proposal', code: 'not_found' }, 404),
  'GET /plan-limits': planLimits,
  // The demo's backend is Herdr, not herdr-core: no restore_screen to turn on
  'GET /hc/restore-screen': () =>
    json({ supported: false, readable: false, on: false }),
  'PUT /hc/restore-screen': unsupported,
  'GET /hc/layout-source': () =>
    json({ supported: false, readable: false, changeable: false }),
  'PUT /hc/layout-source': unsupported,
  // The backend is a current Herdr from its installer: nothing to update,
  // so no button and no command
  'GET /mux-update': () =>
    json({
      backend: 'herdr',
      kind: 'herdr-installer',
      version: DEMO_HERDR_VERSION,
      latest: DEMO_HERDR_VERSION,
      newer: false,
      action: 'none',
      warnings: [],
    }),
  'POST /plan-limits/consent': ({ body }) => {
    demoConsent = !!(body as { enabled?: boolean } | undefined)?.enabled
    return planLimits()
  },
  'POST /plan-limits/statusline': () =>
    json({
      results: [
        {
          key: 'demo-claude',
          name: `${DEMO_HOME}/.claude`,
          outcome: 'installed',
        },
      ],
    }),
  'POST /plan-limits/refresh': () => json({ ok: true }),
  'GET /claude-hook/state': () => json(claudeHookState()),
  'POST /claude-hook/settings': ({ body }) => {
    demoClaudeHook = !!(body as { enabled?: boolean } | undefined)?.enabled
    return json({
      results: [
        {
          key: 'demo-claude',
          name: `${DEMO_HOME}/.claude`,
          outcome: demoClaudeHook ? 'installed' : 'removed',
        },
      ],
      state: claudeHookState(),
    })
  },
  'GET /stream-token': () => json({ token: 'demo' }),
  'POST /tabs': createTab,
  'PATCH /tabs/{id}': changeTab,
  'DELETE /tabs/{id}': changeTab,
  'POST /tabs/{id}/select': selectTab,
  'POST /tabs/{id}/move': moveTab,
  'POST /groups': createGroup,
  'PATCH /groups/{id}': changeGroup,
  'DELETE /groups/{id}': changeGroup,
  'POST /groups/{id}/move': moveGroup,
  'GET /recent-groups': recentGroups,
  'DELETE /recent-groups/{id}': removeRecent,
  'GET /worktrees': worktrees,
  'PATCH /panes/{id}': changePane,
  'DELETE /panes/{id}': changePane,
  'POST /panes/{id}/split': splitPane,
  'POST /panes/{id}/zoom': paneOk,
  'POST /panes/{id}/swap': paneOk,
  'POST /panes/{id}/resize': paneOk,
  'POST /panes/{id}/keys': paneWrite,
  'POST /panes/{id}/scroll': paneWrite,
  'GET /panes/{id}/text': paneText,
  'GET /panes/{id}/agent/subagents': subagents,
  'GET /panes/{id}/agent/subagents/{agentId}/transcript': subagentTranscript,
}
