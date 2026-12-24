// One name per API for a request the PWA made, so that requests are counted
// per API: the ids in the path folded to {id}, the query parameters that make
// it another read (another cost) kept, the others dropped.
//
//   /api/mux/panes/%251/agent/prompt      panes/{id}/agent/prompt
//   /api/mux/overview?limits=1&pane=%251  overview?pane=
//   /api/mux/overview?limits=1            overview
//   /api/machines/<id>/mux/snapshot       machines/{id}/mux/snapshot
//
// The request budget (pwa/e2e/request-budget.ts) names requests with it. A
// name may be written down (a CI log, a record in the repository), so it only
// ever holds words of the lists below, never what the request carried: a
// workspace, a path, a pane or a job shows as {id}, and so does a word of a
// new route until it is added here.

// The words of the routes under /api/mux
const WORDS = new Set(
  `activity agent agent-start-flags alerts answer apply approve asks blame branch changes ci claude-hook
  cli-start-mode close command commands commit content create debug delete devices diff dismiss dispatch document
  download env event files find finish grants group groups hc health history hold html image interrupt issues jobs
  key keys layout-source login-links logout machines mentioned message move mux mux-update off open-local
  open-windows overview pair panes places plan-limits pr-triggers prompt proposal push raw recent recent-groups
  reload rename reported resize restore restore-screen resume retry run runs schedule-preview schedule-proposals
  schedules scroll search settings signins snapshot split start state stream stream-token submit-draft subagents
  subscribe summary swap system tabs tasks templates test text touched transcript trash tree ui undo uploads usage
  webhook worktree-setup worktrees zoom`.split(/\s+/),
)

// The query parameters that make a read another one, in the order they are
// written, each with the values that are kept; any other value is dropped
// ("pane=")
const PARAMS = { only: ['accounts'], pane: [], all: ['1'] }

// The API's name for url (absolute, or a path), with its method unless it is
// a GET; undefined for a request that is not an API's.
export function apiName(url, method = 'GET') {
  const { pathname, searchParams } = new URL(url, 'http://127.0.0.1')
  if (!pathname.startsWith('/api/')) return undefined
  const segments = pathname.slice('/api/'.length).split('/').filter(Boolean)
  if (segments[0] === 'mux') segments.shift()
  const path = segments.map((s) => (WORDS.has(s) ? s : '{id}')).join('/')
  const query = Object.entries(PARAMS)
    .filter(([name]) => searchParams.has(name))
    .map(([name, kept]) => {
      const value = searchParams.get(name)
      return `${name}=${kept.includes(value) ? value : ''}`
    })
  const name = query.length ? `${path}?${query.join('&')}` : path
  return method === 'GET' ? name : `${method} ${name}`
}
