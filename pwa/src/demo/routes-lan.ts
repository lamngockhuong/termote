import type { LanNetworkRef } from '../utils/lan-network'
import { fail, type Handler, json } from './http'
import { DEMO_SUBNET, type DemoState, iso, newId } from './state'

// The networks LAN access is trusted on. The demo's machine is on one
// network, trusted until the visitor stops trusting it: the banner then
// shows, and trusting it again hides it.

const DEMO_LAN_ID = 'demo-network'

const trusted = (state: DemoState) =>
  state.lan.networks.some((n) => n.subnet === DEMO_SUBNET)

export function lanRef(state: DemoState): LanNetworkRef | undefined {
  if (trusted(state)) return undefined
  return {
    id: DEMO_LAN_ID,
    trust: 'ok',
    noAuth: false,
    blocking: state.lan.block,
  }
}

const view: Handler = ({ state }) =>
  json({
    state: trusted(state) ? 'trusted' : 'unknown',
    ...lanRef(state),
    block: state.lan.block,
    fileUnusable: false,
    networks: state.lan.networks.map((n) => ({
      ...n,
      inUse: n.subnet === DEMO_SUBNET,
    })),
    current: [{ subnet: DEMO_SUBNET, trusted: trusted(state) }],
    unidentified: [],
    served: state.lan.block && trusted(state) ? [DEMO_SUBNET] : [],
  })

export const LAN_ROUTES: Record<string, Handler> = {
  'GET /lan-network': view,
  'POST /lan-network/trust': (req) => {
    const { state, body } = req
    if (trusted(state) || body?.id !== DEMO_LAN_ID)
      return fail(409, 'network_changed', 'the network is trusted already')
    state.lan.networks.push({
      id: newId(state),
      subnet: DEMO_SUBNET,
      addedAt: iso(state),
    })
    return view(req)
  },
  'POST /lan-network/block': (req) => {
    if (typeof req.body?.enabled !== 'boolean')
      return fail(400, 'invalid_request', 'enabled is missing')
    req.state.lan.block = req.body.enabled
    return view(req)
  },
  'DELETE /lan-network/trusted/{id}': (req) => {
    const { state, params } = req
    const at = state.lan.networks.findIndex((n) => n.id === params.id)
    if (at < 0) return fail(404, 'unknown_network', 'no such network')
    state.lan.networks.splice(at, 1)
    return view(req)
  },
}
