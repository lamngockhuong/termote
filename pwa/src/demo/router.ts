import { fail, type Handler, unsupported } from './http'
import { AGENT_ROUTES, advanceTurns } from './routes-agent'
import { FILES_ROUTES } from './routes-files'
import { JOB_ROUTES } from './routes-jobs'
import { LAN_ROUTES } from './routes-lan'
import { MUX_ROUTES } from './routes-mux'
import { SCHEDULE_ROUTES } from './routes-schedules'
import { STORE_ROUTES } from './routes-store'
import type { DemoState } from './state'

// The demo's /api/mux: "METHOD /path" to its handler, {name} matching one
// path segment. Every route the PWA can call is here; one that is not is a
// bug the demo reports (console.error, which fails the demo's E2E spec).

// What the demo cannot offer: sign-in, pairing, push, alert destinations and
// image uploads. The snapshot's caps hide them; a call that comes anyway is
// told so.
const REFUSED: Record<string, Handler> = {
  'POST /logout': unsupported,
  'GET /push/key': unsupported,
  'POST /push/subscribe': unsupported,
  'DELETE /push/subscribe': unsupported,
  // No outside alert destination: the snapshot never offers it (caps.alertWebhook)
  'GET /alerts/webhook': unsupported,
  'PUT /alerts/webhook': unsupported,
  'DELETE /alerts/webhook': unsupported,
  'POST /alerts/webhook/test': unsupported,
  // No UI debug log: the snapshot never offers it (caps.clientDebug), and
  // ?debug-ui gets what a server without it answers, which turns it off
  'POST /debug/ui': () =>
    fail(503, 'client_debug_unavailable', 'UI debug log not available'),
  'GET /devices': unsupported,
  'POST /devices/pair': unsupported,
  'DELETE /devices/{id}': unsupported,
  'GET /signins': unsupported,
  'DELETE /signins': unsupported,
  'DELETE /signins/{id}': unsupported,
  'POST /uploads': unsupported,
  'POST /worktrees': unsupported,
  'POST /worktrees/open': unsupported,
  'DELETE /worktrees/{id}': unsupported,
  'GET /worktrees/{id}/nested-repos': unsupported,
  // No worktree setup either: the snapshot never offers it (caps.worktreeSetup)
  'GET /worktree-setup': unsupported,
  'PUT /worktree-setup': unsupported,
  'DELETE /worktree-setup': unsupported,
  'GET /worktree-setup/suggest': unsupported,
  'POST /worktree-setup/rerun': unsupported,
  'GET /worktree-setup/runs/{id}': unsupported,
  'GET /worktree-setup/runs/{id}/log': unsupported,
  'GET /worktree-setup/proposal': unsupported,
  'POST /worktree-setup/proposal/apply': unsupported,
  'DELETE /worktree-setup/proposal': unsupported,
}

// No pull request trigger: the demo reads no GitHub. The server's answer
// when it keeps none, which hides the Plan's section
const noTriggers: Handler = () =>
  fail(503, 'schedules_unavailable', 'no pull request triggers in the demo')
const NO_PR_TRIGGERS: Record<string, Handler> = {
  'GET /pr-triggers': noTriggers,
  'POST /pr-triggers': noTriggers,
  'POST /pr-triggers/{id}': noTriggers,
  'POST /pr-triggers/{id}/reviewers': noTriggers,
  'PUT /pr-triggers/{id}': noTriggers,
  'DELETE /pr-triggers/{id}': noTriggers,
  'GET /pr-triggers/default-base': noTriggers,
  'DELETE /pr-triggers/legacy': noTriggers,
  'DELETE /pr-trigger-proposals/{id}': noTriggers,
  'GET /pr-trigger-authors': noTriggers,
  'GET /pr-trigger-matches': noTriggers,
}

export const ROUTES: Record<string, Handler> = {
  ...MUX_ROUTES,
  ...AGENT_ROUTES,
  ...FILES_ROUTES,
  ...STORE_ROUTES,
  ...JOB_ROUTES,
  ...LAN_ROUTES,
  ...SCHEDULE_ROUTES,
  ...NO_PR_TRIGGERS,
  ...REFUSED,
}

interface Route {
  method: string
  segments: string[]
  params: number
  handler: Handler
}

// Literal segments win over {name} ones: /templates/import before
// /templates/{id}
const TABLE: Route[] = Object.entries(ROUTES)
  .map(([key, handler]) => {
    const [method, path] = key.split(' ')
    const segments = path.split('/').slice(1)
    const params = segments.filter((s) => s.startsWith('{')).length
    return { method, segments, params, handler }
  })
  .sort((a, b) => a.params - b.params)

function match(
  method: string,
  path: string,
): { handler: Handler; params: Record<string, string> } | null {
  const parts = path.split('/').slice(1)
  for (const route of TABLE) {
    if (route.method !== method || route.segments.length !== parts.length)
      continue
    const params: Record<string, string> = {}
    const fits = route.segments.every((seg, i) => {
      if (!seg.startsWith('{')) return seg === parts[i]
      if (!parts[i]) return false
      try {
        params[seg.slice(1, -1)] = decodeURIComponent(parts[i])
      } catch {
        // A malformed escape names nothing
        return false
      }
      return true
    })
    if (fits) return { handler: route.handler, params }
  }
  return null
}

export const API_PREFIX = '/api/mux'

// Answers one request to /api/mux/*; url is absolute
export async function route(
  state: DemoState,
  method: string,
  url: URL,
  body: unknown,
): Promise<Response> {
  const path = url.pathname.slice(API_PREFIX.length)
  const found = match(method, path)
  if (!found) {
    console.error('demo: unhandled', method, path)
    return new Response(JSON.stringify({ error: 'not in the demo' }), {
      status: 501,
      headers: { 'Content-Type': 'application/json' },
    })
  }
  let parsed: unknown
  if (typeof body === 'string' && body !== '') {
    try {
      parsed = JSON.parse(body)
    } catch {
      parsed = undefined
    }
  }
  advanceTurns(state)
  return found.handler({
    method,
    path,
    params: found.params,
    query: url.searchParams,
    body: parsed,
    state,
  })
}
