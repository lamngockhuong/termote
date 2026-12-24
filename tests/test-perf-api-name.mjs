// Tests for scripts/perf/api-name.mjs, the name an API's requests are counted
// under. Usage: make test-perf
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { apiName } from '../scripts/perf/api-name.mjs'

const cases = [
  ['a plain read', '/api/mux/snapshot', 'snapshot'],
  ['an absolute URL', 'http://127.0.0.1:7680/api/mux/system', 'system'],
  ['a tmux pane id', '/api/mux/panes/%251/agent/prompt', 'panes/{id}/agent/prompt'],
  ['a Herdr pane id', '/api/mux/panes/w1:pa/agent/prompt', 'panes/{id}/agent/prompt'],
  ['a cursor', '/api/mux/panes/%251/agent/transcript?cursor=abc', 'panes/{id}/agent/transcript'],
  ['a folder', '/api/mux/panes/%251/files/changes?root=%2Fhome%2Falice%2Facme', 'panes/{id}/files/changes'],
  ['a workspace name', '/api/mux/groups/acme-api/move', 'groups/{id}/move'],
  ['every pane', '/api/mux/overview?limits=1', 'overview'],
  ['the accounts alone', '/api/mux/overview?limits=1&only=accounts', 'overview?only=accounts'],
  ['an unknown value', '/api/mux/overview?only=acme', 'overview?only='],
  ['one pane', '/api/mux/overview?pane=%251&limits=1', 'overview?pane='],
  ['every job', '/api/mux/jobs?all=1&listHash=f9ec', 'jobs?all=1'],
  ['the parameters in one order', '/api/mux/overview?pane=x&only=accounts', 'overview?only=accounts&pane='],
  ['a machine', '/api/machines/0123456789abcdef/mux/snapshot', 'machines/{id}/mux/snapshot'],
  ['a route it does not know', '/api/mux/acme/list', '{id}/{id}'],
  ['not an API', '/assets/index.js', undefined],
]
for (const [what, url, name] of cases) test(what, () => assert.equal(apiName(url), name))

test('a write names its method', () => {
  assert.equal(apiName('/api/mux/panes/%251/agent/message', 'POST'), 'POST panes/{id}/agent/message')
})
