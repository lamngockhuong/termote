import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import cliMessages from '../../../desktop/internal/core/cli_messages.txt?raw'
import type { MuxSnapshot } from '../hooks/use-mux-api'
import {
  AGENT_REASONS,
  fetchBackendOffer,
  putOffSwitch,
  SWITCH_LATER_KEY,
  switchBackend,
  switchPutOff,
} from './backend-switch'
import { resetPaneKeys, setPaneKeys } from './pane-remap'

const desktop = vi.hoisted(() => ({ on: true }))
vi.mock('./desktop', async (orig) => ({
  ...(await orig<typeof import('./desktop')>()),
  isDesktop: () => desktop.on,
}))
const fetchMock = vi.fn()
const answer = (body: unknown, status = 200) =>
  fetchMock.mockResolvedValueOnce(
    new Response(typeof body === 'string' ? body : JSON.stringify(body), {
      status,
    }),
  )

beforeEach(() => {
  desktop.on = true
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
  localStorage.clear()
  resetPaneKeys()
})
afterEach(() => vi.unstubAllGlobals())

describe('fetchBackendOffer', () => {
  it('reads what the app offers', async () => {
    answer({
      saved: 'tmux',
      savedName: 'psmux',
      to: ['hc', 'nope', 3],
      back: 'zellij',
      backName: 'Zellij',
      resume: true,
    })
    expect(await fetchBackendOffer()).toEqual({
      saved: 'tmux',
      savedName: 'psmux',
      to: ['hc'],
      back: 'zellij',
      backName: 'Zellij',
      resume: true,
    })
    answer({ saved: 'hc', back: 'tmux' })
    expect(await fetchBackendOffer()).toEqual({
      saved: 'hc',
      savedName: 'hc',
      to: [],
      back: 'tmux',
      backName: 'tmux',
      resume: false,
    })
  })

  it('is null for an older Termote or app, and in a browser', async () => {
    answer({ saved: '', to: [], back: '' })
    expect(await fetchBackendOffer()).toBeNull()
    answer({}, 404)
    expect(await fetchBackendOffer()).toBeNull()
    fetchMock.mockRejectedValueOnce(new Error('down'))
    expect(await fetchBackendOffer()).toBeNull()
    fetchMock.mockClear()
    desktop.on = false
    expect(await fetchBackendOffer()).toBeNull()
    expect(await switchBackend('hc')).toEqual({ kind: 'failed' })
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe('switchBackend', () => {
  it.each([
    [{ state: 'done' }, 200, { kind: 'done', agents: [] }],
    [
      {
        state: 'done',
        agents: [
          null,
          { state: 'odd' },
          { workspace: 'api', name: 'claude', state: 'moved' },
          { state: 'stays', reason: 'working', command: 'x', tab: 'tab 2' },
          { state: 'failed', reason: '<b>' },
        ],
      },
      200,
      {
        kind: 'done',
        agents: [
          {
            workspace: 'api',
            name: 'claude',
            tab: '',
            state: 'moved',
            command: '',
          },
          {
            workspace: '',
            name: '',
            tab: 'tab 2',
            state: 'stays',
            reason: 'working',
            command: 'x',
          },
          { workspace: '', name: '', tab: '', state: 'failed', command: '' },
        ],
      },
    ],
    [{ state: 'cancelled' }, 200, { kind: 'cancelled' }],
    [
      { state: 'rolled_back', message: 'why' },
      200,
      { kind: 'rolledBack', message: 'why' },
    ],
    [{ state: 'unfinished' }, 200, { kind: 'unfinished', agents: [] }],
    [{ state: 'new' }, 200, { kind: 'failed' }],
    [{ error: 'x' }, 409, { kind: 'busy' }],
    [{ error: 'why' }, 502, { kind: 'failed', message: 'why' }],
    ['not json', 502, { kind: 'failed' }],
  ])('%j %i', async (body, status, want) => {
    answer(body, status)
    expect(await switchBackend('hc')).toEqual(want)
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ to: 'hc' })
  })

  it('fails when the app does not answer', async () => {
    fetchMock.mockRejectedValueOnce(new Error('down'))
    expect(await switchBackend('hc')).toEqual({ kind: 'failed' })
  })
})

describe('Not now', () => {
  const on = (instanceId: string) =>
    setPaneKeys({ instanceId, groups: [] } as unknown as MuxSnapshot, new Map())

  it('is kept per server and per backend suggested', () => {
    on('a')
    expect(switchPutOff('hc')).toBe(false)
    putOffSwitch('hc')
    putOffSwitch('hc')
    expect(switchPutOff('hc')).toBe(true)
    expect(switchPutOff('herdr')).toBe(false)
    on('b')
    expect(switchPutOff('hc')).toBe(false)
    expect(localStorage.getItem(SWITCH_LATER_KEY)).toBe('["a:hc"]')
  })

  it('reads a broken value as none, and survives a full storage', () => {
    for (const v of ['{', '3']) {
      localStorage.setItem(SWITCH_LATER_KEY, v)
      expect(switchPutOff('hc')).toBe(false)
    }
    const set = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('full')
      })
    putOffSwitch('hc')
    set.mockRestore()
    expect(switchPutOff('hc')).toBe(false)
  })
})

// The CLI, the app and this page know the same reasons.
it('has words for every reason an agent stays', () => {
  expect(cliMessages).toContain(
    `backend-switch-agent-reasons: ${AGENT_REASONS.join(' ')}\n`,
  )
})
